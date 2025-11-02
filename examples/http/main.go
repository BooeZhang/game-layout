package main

import (
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"

	"game-layout/internal/hall"
	"game-layout/pkg/network/codec"
)

var (
	c net.Conn

	frameCodec = codec.NewFrameCodec(1024 * 1024) // 1MB 上限, 可调整
	msgCodec   = codec.NewMessageCodec()          // 使用默认编解码(可加压缩/加密选项)
)

type Message struct {
	MsgType uint32    `json:"msgType"`
	Data    hall.Args `json:"data"`
}

func handler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Only POST allowed", http.StatusMethodNotAllowed)
		return
	}
	defer func() {
		if err := r.Body.Close(); err != nil {
			log.Printf("close body err: %v", err)
		}
	}()

	var in Message
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "read body fail", http.StatusBadRequest)
		return
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		http.Error(w, "json invalid", http.StatusBadRequest)
		return
	}

	// 业务数据序列化成字节
	payload, err := json.Marshal(in.Data)
	if err != nil {
		http.Error(w, "marshal data fail", http.StatusInternalServerError)
		return
	}

	// 构造协议消息(二进制)
	msg := codec.NewMessage(in.MsgType, payload)

	encoded, err := msgCodec.Encode(msg)
	if err != nil {
		http.Error(w, "encode fail", http.StatusInternalServerError)
		return
	}

	if c == nil {
		http.Error(w, "tcp not ready", http.StatusServiceUnavailable)
		return
	}

	// 调试: 打印前2字节魔数
	if len(encoded) >= 2 {
		log.Printf("send magic bytes: % X", encoded[:2])
	}

	if err := frameCodec.WriteFrame(c, encoded); err != nil {
		log.Printf("write frame fail: %v", err)
		http.Error(w, "send fail", http.StatusInternalServerError)
		return
	}

	w.Write([]byte("ok"))
}

func main() {
	http.HandleFunc("/msg", handler)
	log.Println("HTTP 服务启动，监听 :5555")

	// TCP 连接演示
	go func() {
		conn, err := net.Dial("tcp", ":8000")
		if err != nil {
			log.Fatal(err)
		}
		c = conn
	}()

	log.Fatal(http.ListenAndServe(":5555", nil))
}
