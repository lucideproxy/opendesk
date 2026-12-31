//go:build windows

package foundation

import "github.com/lucideproxy/opendesk/host/internal/win32"

var (
	categoryVideoEncoder = win32.Identifier("f79eac7d-e545-4387-bdee-d647d7bde42a")
	majorTypeVideo       = win32.Identifier("73646976-0000-0010-8000-00aa00389b71")
	formatNV12           = win32.Identifier("3231564e-0000-0010-8000-00aa00389b71")
	formatH264           = win32.Identifier("34363248-0000-0010-8000-00aa00389b71")

	keyMajorType        = win32.Identifier("48eba18e-f8c9-4687-bf11-0a74c9f96a8f")
	keySubtype          = win32.Identifier("f7e34c9a-42e8-4714-b74b-cb29d72c35e5")
	keyAverageBitrate   = win32.Identifier("20332624-fb0d-4d9e-bd0d-cbf6786c102e")
	keyFrameSize        = win32.Identifier("1652c33d-d6b2-4012-b834-72030849a37d")
	keyFrameRate        = win32.Identifier("c459a2e8-3d2c-4e44-b132-fee5156c7bb0")
	keyPixelAspectRatio = win32.Identifier("c6376a1e-8d0a-4027-be45-6d9a0ad39bb6")
	keyInterlaceMode    = win32.Identifier("e2724bb8-e676-4806-b4b2-a8d6efb44ccd")
	keyProfile          = win32.Identifier("ad76a80b-2d5c-4e0b-b375-64e520137036")
	keySequenceHeader   = win32.Identifier("3c036de7-3ad0-4c9e-9216-ee6d6ac21cb3")

	keyAsynchronous = win32.Identifier("f81a699a-649a-497d-8c73-29f8fed6ad7a")
	keyUnlock       = win32.Identifier("e5666d6b-3422-4eb6-a421-da7db1f8e207")
	keyD3D11Aware   = win32.Identifier("206b4fc8-fcf9-4c51-afe3-9764369e33a0")
	keyVendor       = win32.Identifier("3aecb0cc-035b-4bcc-8185-2b8d551ef3af")
	keyFriendlyName = win32.Identifier("314ffbae-5b41-4c95-9c19-4e7d586face3")
	keyAdapter      = win32.Identifier("1d39518c-e220-4da8-a07f-ba172552d6b1")

	interfaceUnknown        = win32.Identifier("00000000-0000-0000-c000-000000000046")
	interfaceCallback       = win32.Identifier("a27003cf-2354-4f2a-8d6a-ab7cff15437e")
	interfaceSample         = win32.Identifier("c40a00f2-b93a-4d80-ae8c-5a1c634f58e4")
	interfaceTransform      = win32.Identifier("bf94c121-5b05-4e6f-8000-ba598961414d")
	interfaceEventGenerator = win32.Identifier("2cd0bd52-bcd5-4b89-b62c-eadc0c031e7d")
	interfaceCodec          = win32.Identifier("901db4c7-31ce-41a2-85dc-8fa0bf41b8da")
	interfaceTexture        = win32.Identifier("6f15aaf2-d208-4e89-9ab4-489535d34f9c")
)
