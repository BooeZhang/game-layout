package main

import (
	"context"
	"log"
	"time"

	"github.com/rcrowley/go-metrics"
	"github.com/rpcxio/libkv/store"
	"github.com/rpcxio/rpcx-etcd/serverplugin"
	"github.com/smallnest/rpcx/server"
)

type Args struct {
	A, B int
}

type Reply struct {
	C int
}

type UU struct {
}

func (u *UU) Login(ctx context.Context, args Args, reply *Reply) error {
	reply.C = args.A + args.B
	return nil
}

func main() {
	s := server.NewServer()
	addRegistryPlugin(s)

	err := s.RegisterName("hallService", new(UU), "")
	if err != nil {
		log.Fatal(err)
	}
	s.Serve("tcp", ":9000")
}

func addRegistryPlugin(s *server.Server) {
	ops := &store.Config{
		ConnectionTimeout: 5 * time.Second,
		PersistConnection: true,
		Username:          "root",
		Password:          "root",
	}
	r := &serverplugin.EtcdV3RegisterPlugin{
		ServiceAddress: "tcp@" + ":9000",
		EtcdServers:    []string{"127.0.0.1:2379"},
		BasePath:       "game/service",
		Metrics:        metrics.NewRegistry(),
		UpdateInterval: time.Minute,
		Options:        ops,
	}
	err := r.Start()
	if err != nil {
		log.Fatal(err)
	}
	s.Plugins.Add(r)
}
