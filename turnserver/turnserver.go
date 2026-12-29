package turnserver

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/turn/v5"
	"github.com/pion/webrtc/v4"
)

const credentialsRotationInterval = 24 * time.Hour

var usernameCounter atomic.Uint32

var Address string
var AllowPrivatePeer bool

type credentials struct {
	username string
	password string
}

var server struct {
	mu                          sync.Mutex
	addresses                   []net.Addr
	server                      *turn.Server
	oldCredentials, credentials credentials
	credentialsTime             time.Time
}

func publicAddresses() ([]net.IP, error) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}

	var as []net.IP

	for _, addr := range addrs {
		switch addr := addr.(type) {
		case *net.IPNet:
			a := addr.IP.To4()
			if a == nil {
				continue
			}
			if !a.IsGlobalUnicast() {
				continue
			}
			if a.IsPrivate() {
				continue
			}
			// CGNAT
			if a[0] == 100 && a[1] >= 64 && a[1] <= 127 {
				continue
			}
			as = append(as, a)
		}
	}
	return as, nil
}

func listener(a net.IP, port int, relay net.IP) (*turn.PacketConnConfig, *turn.ListenerConfig) {
	var pcc *turn.PacketConnConfig
	var lc *turn.ListenerConfig
	s := net.JoinHostPort(a.String(), strconv.Itoa(port))

	var g turn.RelayAddressGenerator
	if relay == nil || relay.IsUnspecified() {
		g = &turn.RelayAddressGeneratorNone{
			Address: a.String(),
		}
	} else {
		g = &turn.RelayAddressGeneratorStatic{
			RelayAddress: relay,
			Address:      a.String(),
		}
	}

	p, err := net.ListenPacket("udp4", s)
	if err == nil {
		pcc = &turn.PacketConnConfig{
			PacketConn:            p,
			RelayAddressGenerator: g,
			PermissionHandler:     permissionHandler,
		}
	} else {
		log.Printf("TURN: listenPacket(%v): %v", s, err)
	}

	l, err := net.Listen("tcp4", s)
	if err == nil {
		lc = &turn.ListenerConfig{
			Listener:              l,
			RelayAddressGenerator: g,
			PermissionHandler:     permissionHandler,
		}
	} else {
		log.Printf("TURN: listen(%v): %v", s, err)
	}

	return pcc, lc
}

// permissionHandler rejects local and private addresses.
// It does not reject CGNAT.
func permissionHandler(client net.Addr, peer net.IP) bool {
	if !peer.IsGlobalUnicast() {
		return false
	}

	if !AllowPrivatePeer && peer.IsPrivate() {
		return false
	}

	return true
}

func makeCredentials() (credentials, error) {
	username := fmt.Sprintf("galene%v", usernameCounter.Add(1))

	buf := make([]byte, 16)
	_, err := rand.Read(buf)
	if err != nil {
		return credentials{}, err
	}
	password, err := base64.RawStdEncoding.EncodeToString(buf), nil
	if err != nil {
		return credentials{}, err
	}
	return credentials{
		username: username,
		password: password,
	}, nil
}

// called with server locked
func rotateCredentials() error {
	newCredentials, err := makeCredentials()
	if err != nil {
		return err
	}
	server.oldCredentials = server.credentials
	server.credentials = newCredentials
	server.credentialsTime = time.Now()
	return nil
}

// called with server locked
func maybeRotateCredentials() error {
	if time.Since(server.credentialsTime) > credentialsRotationInterval {
		return rotateCredentials()
	}
	return nil
}

func Start() error {
	server.mu.Lock()
	defer server.mu.Unlock()

	if server.server != nil {
		return nil
	}

	if Address == "" {
		return errors.New("built-in TURN server disabled")
	}

	ad := Address
	if Address == "auto" {
		ad = ":1194"
	}
	addr, err := net.ResolveUDPAddr("udp4", ad)
	if err != nil {
		return err
	}

	server.oldCredentials, err = makeCredentials()
	if err != nil {
		return err
	}
	server.credentials, err = makeCredentials()
	if err != nil {
		return err
	}
	server.credentialsTime = time.Now()

	var lcs []turn.ListenerConfig
	var pccs []turn.PacketConnConfig

	if addr.IP != nil && !addr.IP.IsUnspecified() {
		a := addr.IP.To4()
		if a == nil {
			return errors.New("couldn't parse address")
		}
		pcc, lc := listener(net.IP{0, 0, 0, 0}, addr.Port, a)
		if pcc != nil {
			pccs = append(pccs, *pcc)
			server.addresses = append(server.addresses, &net.UDPAddr{
				IP:   a,
				Port: addr.Port,
			})
		}
		if lc != nil {
			lcs = append(lcs, *lc)
			server.addresses = append(server.addresses, &net.TCPAddr{
				IP:   a,
				Port: addr.Port,
			})
		}
	} else {
		as, err := publicAddresses()
		if err != nil {
			return err
		}

		if len(as) == 0 {
			return errors.New("no public addresses")
		}

		for _, a := range as {
			pcc, lc := listener(a, addr.Port, nil)
			if pcc != nil {
				pccs = append(pccs, *pcc)
				server.addresses = append(server.addresses,
					&net.UDPAddr{
						IP:   a,
						Port: addr.Port,
					},
				)
			}
			if lc != nil {
				lcs = append(lcs, *lc)
				server.addresses = append(server.addresses,
					&net.TCPAddr{
						IP:   a,
						Port: addr.Port,
					},
				)
			}
		}
	}

	if len(pccs) == 0 && len(lcs) == 0 {
		return errors.New("couldn't establish any listeners")
	}

	log.Printf("Starting built-in TURN server on %v", addr.String())

	server.server, err = turn.NewServer(turn.ServerConfig{
		Realm: "galene.org",
		AuthHandler: func(ra *turn.RequestAttributes) (string, []byte, bool) {
			if ra.Realm != "galene.org" {
				return "", nil, false
			}
			var password string
			server.mu.Lock()
			maybeRotateCredentials()
			if ra.Username == server.credentials.username {
				password = server.credentials.password
			} else if ra.Username == server.oldCredentials.username {
				password = server.oldCredentials.password
			}
			server.mu.Unlock()

			if password == "" {
				return "", nil, false
			}
			return ra.Username, turn.GenerateAuthKey(ra.Username, ra.Realm, password), true
		},
		ListenerConfigs:   lcs,
		PacketConnConfigs: pccs,
	})

	if err != nil {
		server.addresses = nil
		return err
	}

	return nil
}

func ICEServers() []webrtc.ICEServer {
	server.mu.Lock()
	defer server.mu.Unlock()

	if len(server.addresses) == 0 {
		return nil
	}

	maybeRotateCredentials()

	var urls []string
	for _, a := range server.addresses {
		switch a := a.(type) {
		case *net.UDPAddr:
			urls = append(urls, "turn:"+a.String())
		case *net.TCPAddr:
			urls = append(urls, "turn:"+a.String()+"?transport=tcp")
		default:
			log.Printf("unexpected TURN address %T", a)
		}
	}

	return []webrtc.ICEServer{
		{
			URLs:       urls,
			Username:   server.credentials.username,
			Credential: server.credentials.password,
		},
	}

}

func Stop() error {
	server.mu.Lock()
	defer server.mu.Unlock()

	server.addresses = nil
	if server.server == nil {
		return nil
	}
	log.Printf("Stopping built-in TURN server")
	err := server.server.Close()
	server.server = nil
	return err
}

func StartStop(start bool) error {
	if Address == "auto" {
		if start {
			return Start()
		}
		return Stop()
	} else if Address == "" {
		return Stop()
	}
	return Start()
}
