package player

import (
	"context"
	"errors"
	"fmt"

	"game-layout/pkg/cache"
	"game-layout/pkg/model"
	"game-layout/pkg/store/index"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// CreateIndex 创建索引
func (store *PlayerStore) createIndex() {
	index.CreateIndex(store.collection, map[string]*index.Index{
		"zone": {
			Model: mongo.IndexModel{
				Keys:    bson.D{{Key: "zone", Value: 1}}, // 1 表示升序，-1 表示降序
				Options: options.Index().SetName("zone"),
			},
		},
	})
}

// PlayerStore 玩家数据存储
type PlayerStore struct {
	collection *mongo.Collection
}

// NewPlayerStore 创建玩家存储实例
func NewPlayerStore(collection *mongo.Collection) *PlayerStore {
	store := &PlayerStore{
		collection: collection,
	}
	store.createIndex()
	return store
}

// 编译期断言：确保 PlayerStore 满足 Persistence 接口
var _ cache.Persistence[string, *model.Player] = (*PlayerStore)(nil)

// Create 在 MongoDB 中创建玩家数据
func (store *PlayerStore) Create(ctx context.Context, data *model.Player) error {
	_, err := store.collection.InsertOne(ctx, data)
	if err != nil {
		return err
	}
	return nil
}

// LoadFromDB 从 MongoDB 加载玩家数据
func (store *PlayerStore) LoadFromDB(ctx context.Context, uid string) (*model.Player, error) {
	var p model.Player
	err := store.collection.FindOne(ctx, bson.M{"_id": uid}).Decode(&p)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, fmt.Errorf("player %d not found in mongodb: %w", uid, err)
		}
		return nil, err
	}
	return &p, nil
}

// SaveToDB 保存单个玩家数据
func (store *PlayerStore) SaveToDB(entity *model.Player) error {
	if entity == nil {
		return errors.New("cannot save a nil entity")
	}
	// 使用 Upsert: 如果文档存在则替换，不存在则创建。
	filter := bson.M{"_id": entity.GetKey()}
	opts := options.Replace().SetUpsert(true)
	_, err := store.collection.ReplaceOne(context.Background(), filter, entity, opts)
	return err
}

// FlushDirtyToDB 批量保存脏实体到数据库（供缓存层调用）
func (store *PlayerStore) FlushDirtyToDB(entities []*cache.DirtyData[*model.Player]) error {
	if len(entities) == 0 {
		return nil
	}

	models := make([]mongo.WriteModel, 0, len(entities))
	for _, entity := range entities {
		if entity == nil {
			continue
		}

		uid := entity.Entity.GetKey()
		version := entity.Entity.GetVersion()
		dirtyPaths := entity.DirtyPaths

		var mod mongo.WriteModel
		_, isFullUpdate := dirtyPaths["*"]
		isNew := version == 1 // 版本号为1是新建

		if isFullUpdate || isNew {
			filter := bson.M{"_id": uid}
			// 对于非新建的全量更新，可以加入乐观锁来防止覆盖较新的版本
			if !isNew {
				filter["version"] = version - 1
			}
			replacement := entity.Entity
			mod = mongo.NewReplaceOneModel().SetFilter(filter).SetReplacement(replacement).SetUpsert(true)
		} else { // 部分更新
			setDoc := bson.M{}
			for path, value := range dirtyPaths {
				setDoc[path] = value
			}
			// 增量更新也应该增加版本号
			setDoc["version"] = version
			filter := bson.M{"_id": uid, "version": version - 1}
			mod = mongo.NewUpdateOneModel().SetFilter(filter).SetUpdate(bson.M{"$set": setDoc})
		}
		models = append(models, mod)
	}

	if len(models) == 0 {
		return nil
	}

	opts := options.BulkWrite().SetOrdered(false)
	_, err := store.collection.BulkWrite(context.Background(), models, opts)
	if err != nil {
		return fmt.Errorf("player store bulk write failed: %w", err)
	}

	return nil
}
