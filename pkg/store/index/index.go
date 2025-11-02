package index

import (
	"context"
	"os"

	"game-layout/pkg/log"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// Index MongoDB 索引定义
type Index struct {
	exists bool
	Model  mongo.IndexModel
}

func CreateIndex(collection *mongo.Collection, indexes map[string]*Index) {
	// 判定环境变量是否需要创建
	if !isCreateIndexEnabled() {
		return
	}

	ctx := context.Background()
	cursor, err := collection.Indexes().List(ctx)
	if err != nil {
		return
	}
	defer cursor.Close(ctx)
	for cursor.Next(ctx) {
		var index bson.M
		if err := cursor.Decode(&index); err != nil {
			return
		}
		name := index["name"].(string)
		if i, ok := indexes[name]; ok {
			i.exists = true
		}
	}
	for _, v := range indexes {
		if !v.exists {
			name, err := collection.Indexes().CreateOne(ctx, v.Model)
			if err != nil {
				return
			}
			log.Info().Str("collection", collection.Name()).Str("index", name).Msg("Created index")
		}
	}
}

func isCreateIndexEnabled() bool {
	return os.Getenv("ACHERO_MONGO_ENABLE_CREATE_INDEX") == "true"
}
