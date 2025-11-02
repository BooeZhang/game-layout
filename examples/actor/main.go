package main

import (
	"fmt"

	"game-layout/pkg/actor"
)

type Counter struct {
	Value int
}

func main() {
	// 创建 Actor 管理器
	actorManager := actor.NewManager[Counter]()
	defer actorManager.StopAll()

	// 创建 Actor，初始值 0，邮箱容量 16
	ref, err := actorManager.SpawnTyped("counter-1", Counter{Value: 0}, 16, nil)
	if err != nil {
		fmt.Printf("failed to spawn actor: %v\n", err)
		return
	}

	// 多次异步累计
	for i := 0; i < 5; i++ {
		_ = ref.Tell(func(s *Counter) {
			s.Value += 10
		})
	}

	// 发送一个会 panic 的消息（测试 onPanic）
	_ = ref.Tell(func(s *Counter) {
		panic("boom")
	})

	// 优雅停止
	actorManager.Shutdown()
	fmt.Println("Actor stopped.")
}
