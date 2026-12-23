#!/bin/bash
set -euo pipefail

usage="usage: make-dmg.sh <path/to/Dididesk.app> <output.dmg>"
app=${1:?$usage}
image=${2:?$usage}
identity=${DIDIDESK_SIGNING_IDENTITY:--}
notary_key=${DIDIDESK_NOTARY_KEY:-}

if [[ ! -x $app/Contents/MacOS/dididesk-host ]]; then
  echo "$app is not a built Dididesk.app" >&2
  exit 1
fi

if [[ -n $notary_key ]]; then
  if [[ $identity == - ]]; then
    echo "notarizing needs DIDIDESK_SIGNING_IDENTITY" >&2
    exit 2
  fi
  credentials=(
    --key "$notary_key"
    --key-id "${DIDIDESK_NOTARY_KEY_ID:?notarizing needs DIDIDESK_NOTARY_KEY_ID}"
    --issuer "${DIDIDESK_NOTARY_ISSUER_ID:?notarizing needs DIDIDESK_NOTARY_ISSUER_ID}"
  )
fi

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

notarize() {
  local result=$work/notarization.json submitted=0 status id
  xcrun notarytool submit "$image" "${credentials[@]}" \
    --wait --timeout 30m --no-progress --output-format json >"$result" || submitted=$?
  cat "$result" >&2
  status=$(plutil -extract status raw -o - "$result") || status=unknown
  if [[ $submitted -ne 0 || $status != Accepted ]]; then
    if id=$(plutil -extract id raw -o - "$result"); then
      xcrun notarytool log "$id" "${credentials[@]}" >&2
    fi
    echo "notarization of $image failed with status $status" >&2
    exit 1
  fi
}

require_notarized() {
  local verdict
  if ! verdict=$(spctl --assess --verbose=2 "$@" 2>&1); then
    echo "$verdict" >&2
    exit 1
  fi
  echo "$verdict" >&2
  if [[ $verdict != *"source=Notarized Developer ID"* ]]; then
    echo "Gatekeeper did not report a notarized Developer ID" >&2
    exit 1
  fi
}

mkdir "$work/volume"
ditto "$app" "$work/volume/Dididesk.app"
ln -s /Applications "$work/volume/Applications"
hdiutil create -quiet -volname Dididesk -srcfolder "$work/volume" -format UDZO -ov "$image"

if [[ $identity != - ]]; then
  codesign --force --sign "$identity" --timestamp --identifier dev.dididesk.host.dmg "$image"
fi
hdiutil verify -quiet "$image"

if [[ -n $notary_key ]]; then
  notarize
  xcrun stapler staple -q "$image"
  xcrun stapler validate -q "$image"
  require_notarized --type open --context context:primary-signature "$image"
  require_notarized --type execute "$app"
fi

echo "$image"
