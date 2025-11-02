package main

import (
	"context"
	"flag"
	"log"
	"time"

	"github.com/rpcxio/libkv/store"
	etcd_client "github.com/rpcxio/rpcx-etcd/client"
	"github.com/smallnest/rpcx/client"
)

var (
	etcdAddr = flag.String("etcdAddr", "localhost:2379", "etcd address")
	basePath = flag.String("base", "/game/service", "prefix path")
)

type Args struct {
	A int
	B int
}

type Reply struct {
	C int
}

func main() {
	d, err := etcd_client.NewEtcdV3Discovery("game/service", "hallService", []string{"127.0.0.1:2379"}, false, &store.Config{
		ConnectionTimeout: 10 * time.Second,
		PersistConnection: true,
		Username:          "root",
		Password:          "root",
	})
	if err != nil {
		log.Fatalf("failed to create etcd discovery: %v", err)
	}
	xclient := client.NewXClient("hallService", client.Failover, client.RoundRobin, d, client.DefaultOption)
	defer xclient.Close()

	args := &Args{
		A: 10,
		B: 20,
	}

	for {
		reply := &Reply{}
		err := xclient.Call(context.Background(), "Login", args, reply)
		if err != nil {
			log.Printf("failed to call: %v\n", err)
			time.Sleep(5 * time.Second)
			continue
		}

		log.Printf("%d * %d = %d", args.A, args.B, reply.C)

		time.Sleep(5 * time.Second)
	}
}
