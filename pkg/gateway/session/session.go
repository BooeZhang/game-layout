package session

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"game-layout/pkg/gateway/transmission"
	"game-layout/pkg/log"
)

// ErrSessionNotFound 会话未找到错误
var ErrSessionNotFound = errors.New("session not found")

// sessionPool Session 对象池
var sessionPool = sync.Pool{
	New: func() any {
		return &Session{}
	},
}

// Session 会话表示一个连接会话
type Session struct {
	UID        string                  // 用户ID
	ConnID     string                  // 连接ID
	GatewayID  string                  // 网关ID
	LoginTime  time.Time               // 登录时间
	lastActive atomic.Int64            // 最后活动时间
	Attributes map[string]any          // 会话属性
	closed     atomic.Bool             // 会话是否已关闭
	conn       transmission.Connection // 关联的连接对象
	mu         sync.RWMutex            // 保护非并发安全字段
}

// acquireSession 从池中获取 Session
func acquireSession(connID, uid, gatewayID string) *Session {
	s := sessionPool.Get().(*Session)

	// 重置 Session 状态
	now := time.Now()
	s.UID = uid
	s.ConnID = connID
	s.GatewayID = gatewayID
	s.LoginTime = now
	s.lastActive.Store(now.Unix())
	s.closed.Store(false)
	s.conn = nil

	return s
}

// releaseSession 将 Session 放回池中
func releaseSession(s *Session) {
	if s == nil {
		return
	}

	// 清理敏感数据
	s.UID = ""
	s.ConnID = ""
	s.GatewayID = ""
	s.LoginTime = time.Time{}
	s.lastActive.Store(0)
	s.closed.Store(true)
	s.conn = nil

	sessionPool.Put(s)
}

// GetLastActive 获取最后活动时间
func (s *Session) GetLastActive() time.Time {
	return time.Unix(s.lastActive.Load(), 0)
}

// UpdateActive 更新活动时间
func (s *Session) UpdateActive() {
	s.lastActive.Store(time.Now().Unix())
}

// IsClosed 检查会话是否已关闭
func (s *Session) IsClosed() bool {
	return s.closed.Load()
}

// Close 关闭会话
func (s *Session) Close() {
	s.closed.Store(true)
}

// GetConnection 获取关联的连接对象
func (s *Session) GetConnection() transmission.Connection {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.conn
}

// Write 通过会话发送数据
func (s *Session) Write(data []byte) error {
	conn := s.GetConnection()
	if conn == nil {
		return errors.New("connection not found")
	}
	if s.IsClosed() {
		return errors.New("session is closed")
	}
	return conn.Write(data)
}

// SetConnection 设置关联的连接对象
func (s *Session) SetConnection(conn transmission.Connection) {
	s.mu.Lock()
	s.conn = conn
	s.mu.Unlock()
}

// SessionManager 会话管理器
type SessionManager struct {
	sessionByConnID sync.Map      // 按连接ID存储的会话 connID -> *Session
	sessionByUID    sync.Map      // 按用户ID存储的会话 UID -> *Session
	gatewayID       string        // 网关ID
	cleanupInterval time.Duration // 清理间隔
	sessionTimeout  time.Duration // 会话超时时间

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewSessionManager 创建会话管理器
func NewSessionManager(gatewayID string) *SessionManager {
	ctx, cancel := context.WithCancel(context.Background())

	sm := &SessionManager{
		gatewayID:       gatewayID,
		cleanupInterval: 30 * time.Second,
		sessionTimeout:  5 * time.Minute,
		ctx:             ctx,
		cancel:          cancel,
	}

	// 启动清理协程
	sm.wg.Add(1)
	go sm.cleanupLoop()

	return sm
}

// CreateSession 创建一个新会话
func (sm *SessionManager) CreateSession(connID, uid string) *Session {
	session := acquireSession(connID, uid, sm.gatewayID)

	// 存储会话
	sm.sessionByConnID.Store(connID, session)
	if uid != "" {
		// 如果该用户已有会话,先清理旧会话
		if oldSession, ok := sm.sessionByUID.Load(uid); ok {
			sm.destroySession(oldSession.(*Session))
		}
		sm.sessionByUID.Store(uid, session)
	}

	log.Debug().
		Str("connID", connID).
		Str("uid", uid).
		Msg("Session created")

	return session
}

// GetSessionByConnID 根据连接ID获取会话
func (sm *SessionManager) GetSessionByConnID(connID string) *Session {
	value, ok := sm.sessionByConnID.Load(connID)
	if !ok {
		return nil
	}
	session := value.(*Session)
	if session.IsClosed() {
		return nil
	}
	return session
}

// GetSessionByUID 根据用户ID获取会话
func (sm *SessionManager) GetSessionByUID(uid string) *Session {
	value, ok := sm.sessionByUID.Load(uid)
	if !ok {
		return nil
	}
	session := value.(*Session)
	if session.IsClosed() {
		return nil
	}
	return session
}

// BindUserID 绑定用户ID到现有会话
func (sm *SessionManager) BindUserID(connID, uid string) error {
	session := sm.GetSessionByConnID(connID)
	if session == nil {
		return ErrSessionNotFound
	}

	session.mu.Lock()
	oldUserID := session.UID
	session.UID = uid
	session.mu.Unlock()

	// 更新索引
	if oldUserID != "" {
		sm.sessionByUID.Delete(oldUserID)
	}

	// 如果该用户已有会话,先清理旧会话
	if oldSession, ok := sm.sessionByUID.Load(uid); ok {
		if oldSession.(*Session).ConnID != connID {
			sm.destroySession(oldSession.(*Session))
		}
	}

	sm.sessionByUID.Store(uid, session)

	log.Info().
		Str("connID", connID).
		Str("uid", uid).
		Msg("User ID bound to session")

	return nil
}

// DestroySessionByConnID 根据连接ID销毁会话
func (sm *SessionManager) DestroySessionByConnID(connID string) *Session {
	value, ok := sm.sessionByConnID.Load(connID)
	if !ok {
		return nil
	}

	session := value.(*Session)
	sm.destroySession(session)
	return session
}

// DestroySessionByUID 根据用户ID销毁会话
func (sm *SessionManager) DestroySessionByUID(uid string) *Session {
	value, ok := sm.sessionByUID.Load(uid)
	if !ok {
		return nil
	}

	session := value.(*Session)
	sm.destroySession(session)
	return session
}

// destroySession 销毁会话)
func (sm *SessionManager) destroySession(session *Session) {
	if session.IsClosed() {
		return
	}

	session.Close()
	// 关闭关联连接
	_ = session.conn.Close()

	sm.sessionByConnID.Delete(session.ConnID)
	sm.sessionByUID.Delete(session.UID)
	if session.UID != "" {
		sm.sessionByUID.Delete(session.UID)
	}

	log.Debug().
		Str("connID", session.ConnID).
		Str("uid", session.UID).
		Msg("Session destroyed")

	// 将 Session 放回对象池
	releaseSession(session)
}

// cleanupLoop 清理循环
func (sm *SessionManager) cleanupLoop() {
	defer sm.wg.Done()

	ticker := time.NewTicker(sm.cleanupInterval)
	defer ticker.Stop()

	for {
		select {
		case <-sm.ctx.Done():
			return
		case <-ticker.C:
			sm.cleanup()
		}
	}
}

// cleanup 清理超时会话
func (sm *SessionManager) cleanup() {
	now := time.Now()
	var toDelete []*Session

	sm.sessionByConnID.Range(func(key, value any) bool {
		session := value.(*Session)

		// 检查是否超时
		if now.Sub(session.GetLastActive()) > sm.sessionTimeout {
			toDelete = append(toDelete, session)
		}

		return true
	})

	if len(toDelete) > 0 {
		for _, session := range toDelete {
			sm.destroySession(session)
		}

		log.Info().
			Int("count", len(toDelete)).
			Msg("Cleaned up timeout sessions")
	}
}

// ForEach 遍历所有会话
func (sm *SessionManager) ForEach(fn func(*Session) bool) {
	sm.sessionByConnID.Range(func(key, value any) bool {
		session := value.(*Session)
		if !session.IsClosed() {
			return fn(session)
		}
		return true
	})
}

// Close 关闭会话管理器
func (sm *SessionManager) Close() error {
	sm.cancel()
	sm.wg.Wait()

	// 清理所有会话
	sm.sessionByConnID.Range(func(key, value any) bool {
		session := value.(*Session)
		sm.destroySession(session)
		return true
	})

	log.Info().Msg("SessionManager closed")
	return nil
}
