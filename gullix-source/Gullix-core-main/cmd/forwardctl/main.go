// SPDX-License-Identifier: AGPL-3.0-or-later

// forwardctl is a developer tool for driving a node's local control gRPC.
// It is not part of the node release package.
package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	pb "core/core_grpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"gopkg.in/ini.v1"
)

type localAuth string

func (k localAuth) GetRequestMetadata(context.Context, ...string) (map[string]string, error) {
	return map[string]string{"x-gullix-key": string(k)}, nil
}
func (localAuth) RequireTransportSecurity() bool { return true }

func usage() {
	fmt.Fprintln(os.Stderr, "usage: forwardctl -dir <dataDir> -target <peerName> -forward <service> [-listen addr]")
	fmt.Fprintln(os.Stderr, "  -listen  local listen addr (default 127.0.0.1:8888)")
}

func main() {
	dir := flag.String("dir", "", "node data dir")
	target := flag.String("target", "", "peer node name")
	fwd := flag.String("forward", "", "forward service name")
	listen := flag.String("listen", "127.0.0.1:8888", "local listen addr")
	help := flag.Bool("h", false, "show usage")
	flag.Parse()
	if *help {
		usage()
		os.Exit(0)
	}
	if *dir == "" || *target == "" || *fwd == "" {
		usage()
		os.Exit(2)
	}

	cfg, err := ini.Load(filepath.Join(*dir, "config", "core.ini"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "load config:", err)
		os.Exit(1)
	}
	pass := cfg.Section("KeyConfig").Key("PassKey").String()
	addr := cfg.Section("CommonConfig").Key("CoreGRPCAddr").String()

	cert, err := os.ReadFile(filepath.Join(*dir, "config", "control-cert.pem"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "read cert:", err)
		os.Exit(1)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(cert) {
		fmt.Fprintln(os.Stderr, "bad cert")
		os.Exit(1)
	}

	conn, err := grpc.NewClient("passthrough:///"+addr, grpc.WithNoProxy(),
		grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{
			RootCAs: roots, ServerName: "localhost", MinVersion: tls.VersionTLS12,
		})),
		grpc.WithPerRPCCredentials(localAuth(pass)))
	if err != nil {
		fmt.Fprintln(os.Stderr, "dial:", err)
		os.Exit(1)
	}
	defer conn.Close()
	client := pb.NewCoreEngineClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	resp, err := client.OpenForward(ctx, &pb.OpenForwardRequest{
		TargetName:  *target,
		ForwardName: *fwd,
		ListenAddr:  *listen,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "OpenForward error:", err)
		os.Exit(1)
	}
	if !resp.Success {
		fmt.Fprintf(os.Stderr, "OpenForward rejected: target=%s forward=%s listen=%s\n",
			*target, *fwd, *listen)
		os.Exit(1)
	}
	fmt.Printf("OpenForward: success (target=%s forward=%s listen=%s)\n",
		*target, *fwd, *listen)
}
