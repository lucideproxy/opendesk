package protocol

import (
	"math"
	"regexp"

	"github.com/lucideproxy/opendesk/host/internal/protocol/fields"
)

const (
	maxAttempt         = 1_000_000
	maxSDPLength       = 65_536
	maxCandidateLength = 2048
	maxErrorLength     = 512
	maxIceURLs         = 16
	maxSafeInteger     = 1<<53 - 1
)

var (
	iceURLPattern = regexp.MustCompile(`^(stun|stuns|turn|turns):`)

	toHost = parsers{
		"server.ready":      parseReady,
		"server.revoked":    parseRevoked,
		"server.disconnect": func(*fields.Reader) Message { return ServerDisconnect{} },
		"server.error":      parseServerError,
		"session.request":   parseRequest,
		"session.answer":    parseAnswer,
		"session.candidate": parseCandidateMessage,
		"session.end":       parseEnd,
	}
	toViewer = parsers{
		"server.ready":      parseReady,
		"server.presence":   parsePresence,
		"server.error":      parseServerError,
		"session.ice":       parseIce,
		"session.offer":     parseOffer,
		"session.candidate": parseCandidateMessage,
		"session.reject":    parseReject,
		"session.end":       parseEnd,
	}
)

func ParseToHost(data []byte) (Message, error) { return toHost.parse(data) }

func ParseToViewer(data []byte) (Message, error) { return toViewer.parse(data) }

func parseReady(r *fields.Reader) Message {
	ready := ServerReady{
		Role:           fields.OneOf(r, "role", RoleHost, RoleViewer),
		MachineID:      ReadID(r, "machineId"),
		HostOnline:     r.Bool("hostOnline"),
		Routes:         fields.EachOf(r, "routes", routes...),
		RouteTimeoutMs: int(r.Integer("routeTimeoutMs", 500, 60_000)),
	}
	if r.Has("issuers") {
		ready.Issuers = r.MatchEach("issuers", digestPattern)
	}
	return ready
}

func parseRevoked(r *fields.Reader) Message { return ServerRevoked{Issuer: ReadPublicKey(r, "issuer")} }

func parsePresence(r *fields.Reader) Message {
	return ServerPresence{HostOnline: r.Bool("hostOnline")}
}

func parseServerError(r *fields.Reader) Message {
	message := ServerError{
		Code:    fields.OneOf(r, "code", serverErrorCodes...),
		Message: r.StringUpTo("message", maxErrorLength),
	}
	if r.Has("sessionId") {
		message.SessionID = ReadID(r, "sessionId")
	}
	if r.Has("attempt") {
		message.Attempt = readAttempt(r)
	}
	return message
}

func parseRequest(r *fields.Reader) Message {
	message := SessionRequest{
		SessionID: ReadID(r, "sessionId"),
		Attempt:   readAttempt(r),
		Route:     fields.OneOf(r, "route", routes...),
		Grant:     readToken(r, "grant"),
		Challenge: readDigest(r, "challenge"),
		Video:     readVideo(r),
	}
	if r.Has("iceServers") {
		message.IceServers = readIceServers(r)
	}
	if r.Has("browser") {
		message.Browser = readBrowser(r)
	}
	return message
}

func parseIce(r *fields.Reader) Message {
	return SessionIce{
		SessionID:  ReadID(r, "sessionId"),
		Attempt:    readAttempt(r),
		Route:      fields.OneOf(r, "route", routes...),
		RelayOnly:  r.Bool("relayOnly"),
		IceServers: readIceServers(r),
	}
}

func parseOffer(r *fields.Reader) Message {
	return SessionOffer{
		SessionID: ReadID(r, "sessionId"),
		Attempt:   readAttempt(r),
		SDP:       readSDP(r),
		Challenge: readDigest(r, "challenge"),
		Signature: readSignature(r, "signature"),
	}
}

func parseAnswer(r *fields.Reader) Message {
	return SessionAnswer{
		SessionID: ReadID(r, "sessionId"),
		Attempt:   readAttempt(r),
		SDP:       readSDP(r),
		Signature: readSignature(r, "signature"),
	}
}

func parseCandidateMessage(r *fields.Reader) Message {
	message := SessionCandidate{SessionID: ReadID(r, "sessionId"), Attempt: readAttempt(r)}
	if !r.Has("candidate") {
		r.Fail("candidate", "is missing")
	}
	if r.Present("candidate") {
		message.Candidate = readCandidate(r)
	}
	return message
}

func parseReject(r *fields.Reader) Message {
	return SessionReject{
		SessionID: ReadID(r, "sessionId"), Attempt: readAttempt(r), Code: fields.OneOf(r, "code", rejectCodes...),
	}
}

func parseEnd(r *fields.Reader) Message {
	return SessionEnd{
		SessionID: ReadID(r, "sessionId"), Attempt: readAttempt(r), Code: fields.OneOf(r, "code", endCodes...),
	}
}

func readAttempt(r *fields.Reader) int { return int(r.Integer("attempt", 1, maxAttempt)) }

func readSDP(r *fields.Reader) string {
	sdp := r.StringUpTo("sdp", maxSDPLength)
	if sdp == "" {
		r.Fail("sdp", "is empty")
	}
	return sdp
}

func readVideo(r *fields.Reader) VideoRequest {
	child := r.Object("video")
	width, height := readMaxSize(child)
	video := VideoRequest{
		Codecs:    fields.EachOf(child, "codecs", CodecH264High, CodecH264Baseline),
		MaxWidth:  width,
		MaxHeight: height,
		MaxFPS:    int(child.Integer("maxFps", 1, 240)),
	}
	if child.Has("cursor") {
		video.Cursor = fields.OneOf(child, "cursor", CursorInVideo, CursorLocal)
	}
	if len(video.Codecs) == 0 {
		child.Fail("codecs", "is empty")
	}
	r.Adopt("video", child)
	return video
}

func readMaxSize(r *fields.Reader) (width, height int) {
	return int(r.Integer("maxWidth", 320, 7680)), int(r.Integer("maxHeight", 240, 4320))
}

func readBrowser(r *fields.Reader) *SignedInBrowser {
	child := r.Object("browser")
	browser := &SignedInBrowser{
		Key: ReadPublicKey(child, "key"), Label: ReadMachineName(child, "label"),
		SignedInAt: child.Integer("signedInAt", 0, maxSafeInteger),
	}
	r.Adopt("browser", child)
	return browser
}

func readIceServers(r *fields.Reader) []IceServer {
	children := r.Objects("iceServers")
	servers := make([]IceServer, 0, len(children))
	urls := 0
	for _, child := range children {
		server := IceServer{URLs: child.Strings("urls")}
		urls += len(server.URLs)
		for _, url := range server.URLs {
			if !iceURLPattern.MatchString(url) {
				child.Fail("urls", "contains an unknown scheme")
			}
		}
		if child.Has("username") {
			server.Username = child.String("username")
		}
		if child.Has("credential") {
			server.Credential = child.String("credential")
		}
		r.Adopt("iceServers", child)
		servers = append(servers, server)
	}
	if len(servers) > maxIceURLs || urls > maxIceURLs {
		r.Fail("iceServers", "has too many addresses")
	}
	return servers
}

func readCandidate(r *fields.Reader) *Candidate {
	child := r.Object("candidate")
	candidate := &Candidate{Candidate: child.StringUpTo("candidate", maxCandidateLength)}
	if child.Present("sdpMid") {
		candidate.SDPMid = new(child.String("sdpMid"))
	}
	if child.Present("sdpMLineIndex") {
		candidate.SDPMLineIndex = new(uint16(child.Integer("sdpMLineIndex", 0, math.MaxUint16)))
	}
	if child.Present("usernameFragment") {
		candidate.UsernameFragment = new(child.String("usernameFragment"))
	}
	r.Adopt("candidate", child)
	return candidate
}
