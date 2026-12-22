// TCP を中継するプログラム。動作検証で、配信の接続が、閉じられないまま、届かなくなる状態を作るために使う(README「動作検証」)。
//
//		使い方: go run tcp-forwarder.go <待ち受けるアドレス> <中継先のアドレス>
//
//	  - compose.yaml の forwarder が、コンテナの中で動かす。コンテナを一時停止(docker compose pause)すると、
//	    ブラウザとアプリのどちらにも、接続が閉じられたことが伝わらないまま、データだけが、届かなくなる。
//	  - アプリの一部ではなく、検査(make check)の対象でもない。標準ライブラリだけを使う。
package main

import (
	"io"
	"log"
	"net"
	"os"
)

func main() {
	if len(os.Args) != 3 {
		log.Fatal("使い方: tcp-forwarder <待ち受けるアドレス> <中継先のアドレス>")
	}
	listener, err := net.Listen("tcp", os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("中継を始めた: %s → %s", os.Args[1], os.Args[2])
	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Fatal(err)
		}
		go forward(conn, os.Args[2])
	}
}

// forward は、1つの接続を中継する。一方が閉じられたら、もう一方も閉じる。
// 一時停止の間に、アプリが接続を閉じた場合に、動かし直した時点で、ブラウザへ伝えるためである。
func forward(client net.Conn, target string) {
	defer client.Close()
	server, err := net.Dial("tcp", target)
	if err != nil {
		log.Printf("中継先に、接続できない: %v", err)
		return
	}
	defer server.Close()

	done := make(chan struct{}, 2)
	pipe := func(dst, src net.Conn) {
		_, _ = io.Copy(dst, src)
		done <- struct{}{}
	}
	go pipe(server, client)
	go pipe(client, server)
	<-done
}
