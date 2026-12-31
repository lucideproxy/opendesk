package session

import (
	"fmt"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/interceptor/pkg/cc"
	"github.com/pion/interceptor/pkg/gcc"
	"github.com/pion/interceptor/pkg/nack"
	"github.com/pion/interceptor/pkg/report"
	"github.com/pion/interceptor/pkg/twcc"
	"github.com/pion/sdp/v3"
	"github.com/pion/webrtc/v4"

	"github.com/lucideproxy/opendesk/host/internal/protocol"
)

const (
	retransmitWindow    = 2048
	disconnectedTimeout = 3 * time.Second
	failedTimeout       = 12 * time.Second
	keepaliveInterval   = time.Second
	firstPayloadType    = 102
)

var profileLevels = map[protocol.Codec][]string{
	protocol.CodecH264High:     {"64001f", "640c1f"},
	protocol.CodecH264Baseline: {"42e01f"},
}

type peer struct {
	*webrtc.PeerConnection
	estimator cc.BandwidthEstimator
}

func newPeer(
	request protocol.SessionRequest, codec protocol.Codec, hasSound bool, tune func(*webrtc.SettingEngine),
) (*peer, error) {
	created := &peer{}
	engine := &webrtc.MediaEngine{}
	if err := registerVideo(engine, codec); err != nil {
		return nil, err
	}
	if hasSound {
		if err := registerSound(engine); err != nil {
			return nil, err
		}
	}
	interceptors, err := newInterceptors(func(estimator cc.BandwidthEstimator) { created.estimator = estimator })
	if err != nil {
		return nil, err
	}
	api := webrtc.NewAPI(
		webrtc.WithMediaEngine(engine),
		webrtc.WithInterceptorRegistry(interceptors),
		webrtc.WithSettingEngine(newSettings(request.Route, tune)),
	)
	created.PeerConnection, err = api.NewPeerConnection(webrtc.Configuration{
		ICEServers:   iceServers(request.IceServers),
		BundlePolicy: webrtc.BundlePolicyMaxBundle,
	})
	if err != nil {
		return nil, fmt.Errorf("create peer connection: %w", err)
	}
	return created, nil
}

func newSettings(route protocol.Route, tune func(*webrtc.SettingEngine)) webrtc.SettingEngine {
	settings := webrtc.SettingEngine{}
	settings.SetICETimeouts(disconnectedTimeout, failedTimeout, keepaliveInterval)
	settings.SetSrflxAcceptanceMinWait(0)
	settings.SetPrflxAcceptanceMinWait(0)
	if route.IsRelay() {
		settings.SetRelayAcceptanceMinWait(0)
	}
	if tune != nil {
		tune(&settings)
	}
	return settings
}

func registerVideo(engine *webrtc.MediaEngine, codec protocol.Codec) error {
	feedback := []webrtc.RTCPFeedback{
		{Type: webrtc.TypeRTCPFBTransportCC},
		{Type: webrtc.TypeRTCPFBNACK},
		{Type: webrtc.TypeRTCPFBNACK, Parameter: "pli"},
		{Type: webrtc.TypeRTCPFBCCM, Parameter: "fir"},
	}
	for index, profile := range profileLevels[codec] {
		payloadType := webrtc.PayloadType(firstPayloadType + 2*index)
		video := webrtc.RTPCodecParameters{PayloadType: payloadType, RTPCodecCapability: webrtc.RTPCodecCapability{
			MimeType:     webrtc.MimeTypeH264,
			ClockRate:    videoClockRate,
			SDPFmtpLine:  "level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=" + profile,
			RTCPFeedback: feedback,
		}}
		retransmission := webrtc.RTPCodecParameters{PayloadType: payloadType + 1, RTPCodecCapability: webrtc.RTPCodecCapability{
			MimeType:    webrtc.MimeTypeRTX,
			ClockRate:   videoClockRate,
			SDPFmtpLine: fmt.Sprintf("apt=%d", payloadType),
		}}
		for _, parameters := range []webrtc.RTPCodecParameters{video, retransmission} {
			if err := engine.RegisterCodec(parameters, webrtc.RTPCodecTypeVideo); err != nil {
				return fmt.Errorf("register video codec: %w", err)
			}
		}
	}
	for _, uri := range []string{sdp.TransportCCURI, playoutDelayURI} {
		capability := webrtc.RTPHeaderExtensionCapability{URI: uri}
		if err := engine.RegisterHeaderExtension(capability, webrtc.RTPCodecTypeVideo); err != nil {
			return fmt.Errorf("register header extension: %w", err)
		}
	}
	return nil
}

func newInterceptors(onEstimator func(cc.BandwidthEstimator)) (*interceptor.Registry, error) {
	congestion, err := cc.NewInterceptor(func() (cc.BandwidthEstimator, error) {
		estimator, err := gcc.NewSendSideBWE(
			gcc.SendSideBWEInitialBitrate(initialKbps*bitsPerKilobit),
			gcc.SendSideBWEMinBitrate(estimatorKbps*bitsPerKilobit),
			gcc.SendSideBWEMaxBitrate(ceilingKbps*bitsPerKilobit),
			gcc.SendSideBWEPacer(&directPacer{}),
		)
		if err != nil {
			return nil, err
		}
		return newUsageEstimator(estimator), nil
	})
	if err != nil {
		return nil, fmt.Errorf("create congestion control: %w", err)
	}
	congestion.OnNewPeerConnection(func(_ string, estimator cc.BandwidthEstimator) { onEstimator(estimator) })
	sequencing, err := twcc.NewHeaderExtensionInterceptor()
	if err != nil {
		return nil, fmt.Errorf("create transport sequencing: %w", err)
	}
	retransmission, err := nack.NewResponderInterceptor(nack.ResponderSize(retransmitWindow))
	if err != nil {
		return nil, fmt.Errorf("create retransmission: %w", err)
	}
	reports, err := report.NewSenderInterceptor()
	if err != nil {
		return nil, fmt.Errorf("create sender reports: %w", err)
	}
	registry := &interceptor.Registry{}
	for _, factory := range []interceptor.Factory{congestion, sequencing, retransmission, reports} {
		registry.Add(factory)
	}
	return registry, nil
}

func iceServers(servers []protocol.IceServer) []webrtc.ICEServer {
	converted := make([]webrtc.ICEServer, 0, len(servers))
	for _, server := range servers {
		converted = append(converted, webrtc.ICEServer{
			URLs: server.URLs, Username: server.Username, Credential: server.Credential,
		})
	}
	return converted
}
