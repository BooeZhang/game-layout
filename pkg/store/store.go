package store

import (
	"game-layout/pkg/store/player"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// Conf 数据库配置
type Conf struct {
	DbURL           string
	DbName          string
	DbMaxSessionNum uint32
}

// NewStore 创建 Store 实例
func (cfg Conf) NewStore() *Store {
	return NewStore(cfg.DbName, cfg.DbURL, cfg.DbMaxSessionNum)
}

// Store MongoDB 存储结构体
type Store struct {
	client   *mongo.Client
	database string
	Player   *player.PlayerStore
}

// 创建新的 MongoDB 客户端
func newMongoClient(url string, maxConnect uint32) (*mongo.Client, error) {
	clientOptions := options.Client().ApplyURI(url)
	if maxConnect != 0 {
		clientOptions.SetMaxPoolSize(uint64(maxConnect))
	}
	client, err := mongo.Connect(clientOptions)
	if err != nil {
		return nil, err
	}
	return client, nil
}

func NewStore(database string, url string, maxConnect uint32) *Store {
	client, err := newMongoClient(url, maxConnect)
	if err != nil {
		panic(err)
	}
	return &Store{
		client:   client,
		database: database,
		Player:   player.NewPlayerStore(client.Database(database).Collection("Player")),
	}
}
