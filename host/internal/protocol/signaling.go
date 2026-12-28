package protocol

type IceServer struct {
	URLs       []string `json:"urls"`
	Username   string   `json:"username,omitempty"`
	Credential string   `json:"credential,omitempty"`
}

type VideoRequest struct {
	Codecs    []Codec `json:"codecs"`
	MaxWidth  int     `json:"maxWidth"`
	MaxHeight int     `json:"maxHeight"`
	MaxFPS    int     `json:"maxFps"`

	Cursor CursorPlacement `json:"cursor,omitempty"`
}

type Candidate struct {
	Candidate        string  `json:"candidate"`
	SDPMid           *string `json:"sdpMid,omitempty"`
	SDPMLineIndex    *uint16 `json:"sdpMLineIndex,omitempty"`
	UsernameFragment *string `json:"usernameFragment,omitempty"`
}

type ServerReady struct {
	Role           Role     `json:"role"`
	MachineID      string   `json:"machineId"`
	HostOnline     bool     `json:"hostOnline"`
	Routes         []Route  `json:"routes"`
	RouteTimeoutMs int      `json:"routeTimeoutMs"`
	Issuers        []string `json:"issuers,omitzero"`
}

type ServerPresence struct {
	HostOnline bool `json:"hostOnline"`
}

type ServerRevoked struct {
	Issuer string `json:"issuer"`
}

type ServerDisconnect struct{}

type ServerError struct {
	Code      ServerErrorCode `json:"code"`
	Message   string          `json:"message"`
	SessionID string          `json:"sessionId,omitempty"`
	Attempt   int             `json:"attempt,omitempty"`
}

type SessionRequest struct {
	SessionID  string           `json:"sessionId"`
	Attempt    int              `json:"attempt"`
	Route      Route            `json:"route"`
	Grant      string           `json:"grant"`
	Challenge  string           `json:"challenge"`
	Video      VideoRequest     `json:"video"`
	IceServers []IceServer      `json:"iceServers,omitempty"`
	Browser    *SignedInBrowser `json:"browser,omitempty"`
}

type SignedInBrowser struct {
	Key        string `json:"key"`
	Label      string `json:"label"`
	SignedInAt int64  `json:"signedInAt"`
}

type SessionIce struct {
	SessionID  string      `json:"sessionId"`
	Attempt    int         `json:"attempt"`
	Route      Route       `json:"route"`
	RelayOnly  bool        `json:"relayOnly"`
	IceServers []IceServer `json:"iceServers"`
}

type SessionOffer struct {
	SessionID string `json:"sessionId"`
	Attempt   int    `json:"attempt"`
	SDP       string `json:"sdp"`
	Challenge string `json:"challenge"`
	Signature string `json:"signature"`
}

type SessionAnswer struct {
	SessionID string `json:"sessionId"`
	Attempt   int    `json:"attempt"`
	SDP       string `json:"sdp"`
	Signature string `json:"signature"`
}

type SessionCandidate struct {
	SessionID string     `json:"sessionId"`
	Attempt   int        `json:"attempt"`
	Candidate *Candidate `json:"candidate"`
}

type SessionReject struct {
	SessionID string     `json:"sessionId"`
	Attempt   int        `json:"attempt"`
	Code      RejectCode `json:"code"`
}

type SessionEnd struct {
	SessionID string  `json:"sessionId"`
	Attempt   int     `json:"attempt"`
	Code      EndCode `json:"code"`
}

func (ServerReady) Type() string      { return "server.ready" }
func (ServerPresence) Type() string   { return "server.presence" }
func (ServerRevoked) Type() string    { return "server.revoked" }
func (ServerDisconnect) Type() string { return "server.disconnect" }
func (ServerError) Type() string      { return "server.error" }
func (SessionRequest) Type() string   { return "session.request" }
func (SessionIce) Type() string       { return "session.ice" }
func (SessionOffer) Type() string     { return "session.offer" }
func (SessionAnswer) Type() string    { return "session.answer" }
func (SessionCandidate) Type() string { return "session.candidate" }
func (SessionReject) Type() string    { return "session.reject" }
func (SessionEnd) Type() string       { return "session.end" }
