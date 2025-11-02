package model

import (
	"github.com/jinzhu/copier"

	"game-layout/pkg/cache"
	"game-layout/pkg/log"
)

// Player 玩家模型
type Player struct {
	UID     string `bson:"_id"`
	Name    string `bson:"name"`
	Zone    int    `bson:"zone"`
	version int64  `bson:"version"`
}

// NewPlayer 创建一个新的 Player 实例
func NewPlayer(uid string, name string, zone int) *Player {
	p := &Player{
		UID:     uid,
		Name:    name,
		Zone:    zone,
		version: 1,
	}
	return p
}

// GetKey 获取唯一键
func (p *Player) GetKey() string {
	return p.UID
}

// GetVersion 获取版本号
func (p *Player) GetVersion() int64 {
	return p.version
}

// SetVersion 设置版本号
func (p *Player) SetVersion(v int64) {
	p.version = v
}

// Clone 实现深拷贝，用于在更新时创建旧数据的快照
func (p *Player) Clone() cache.DataEntity[string] {
	clone := &Player{}
	err := copier.Copy(&clone, p)
	if err != nil {
		log.Error().Err(err).Msg("Player Clone 失败")
	}
	return clone
}
