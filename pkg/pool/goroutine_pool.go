package pool

import (
	"fmt"
	"reflect"
	"runtime"
	"sync"
	"time"

	"github.com/panjf2000/ants/v2"

	"game-layout/pkg/log"
)

var (
	globalPool      *GoroutinePool
	once            sync.Once
	defaultPoolSize = 1000
)

func init() {
	if err := InitGoroutinePool(defaultPoolSize); err != nil {
		log.Fatal().Err(err).Msg("init goroutine pool failed")
	}
}

// GoroutinePool 全局协程池管理器
type GoroutinePool struct {
	pool     *ants.Pool
	poolSize int
	metrics  *Metrics
	mu       sync.RWMutex
}

// Metrics 协程池指标
type Metrics struct {
	Running int           `json:"running"`
	Waiting int           `json:"waiting"`
	Total   int           `json:"total"`
	Errors  int64         `json:"errors"`
	Uptime  time.Duration `json:"uptime"`
}

// TaskFunc 任务函数类型
type TaskFunc func() error

// InitGoroutinePool 初始化全局协程池
func InitGoroutinePool(poolSize int) error {
	var err error
	once.Do(func() {
		if poolSize <= 0 {
			poolSize = defaultPoolSize
		}

		pool, poolErr := ants.NewPool(poolSize,
			ants.WithExpiryDuration(10*time.Minute),
			ants.WithNonblocking(false),
			ants.WithPreAlloc(true),
		)
		if poolErr != nil {
			err = poolErr
			return
		}

		globalPool = &GoroutinePool{
			pool:     pool,
			poolSize: poolSize,
			metrics: &Metrics{
				Uptime: time.Duration(0),
			},
		}

		// 启动监控协程
		go globalPool.monitor()
	})
	return err
}

// GetGoroutinePool 获取全局协程池实例
func GetGoroutinePool() *GoroutinePool {
	if globalPool == nil {
		_ = InitGoroutinePool(defaultPoolSize)
	}
	return globalPool
}

// Submit 提交任务到协程池
func (gp *GoroutinePool) Submit(task TaskFunc) error {
	gp.mu.Lock()
	defer gp.mu.Unlock()

	err := gp.pool.Submit(func() {
		if err := task(); err != nil {
			gp.metrics.Errors++
			// 可以在这里添加错误日志
			fmt.Printf("Task execution error: %v\n", err)
		}
	})

	if err != nil {
		gp.metrics.Errors++
	}
	return err
}

// SubmitWithArgs 提交带任意参数的任务（使用反射）
func (gp *GoroutinePool) SubmitWithArgs(fn any, args ...any) error {
	fnValue := reflect.ValueOf(fn)
	if fnValue.Kind() != reflect.Func {
		return fmt.Errorf("fn must be a function")
	}

	fnType := fnValue.Type()
	if len(args) != fnType.NumIn() {
		return fmt.Errorf("number of arguments mismatch, expected %d, got %d",
			fnType.NumIn(), len(args))
	}

	return gp.Submit(func() error {
		// 准备参数
		in := make([]reflect.Value, len(args))
		for i, arg := range args {
			in[i] = reflect.ValueOf(arg)
		}

		// 调用函数
		results := fnValue.Call(in)

		// 处理返回值
		if len(results) > 0 {
			if err, ok := results[len(results)-1].Interface().(error); ok {
				return err
			}
		}

		return nil
	})
}

// SubmitWithTimeout 带超时的任务提交
func (gp *GoroutinePool) SubmitWithTimeout(task TaskFunc, timeout time.Duration) error {
	timeoutTask := func() error {
		done := make(chan struct{})
		var taskErr error

		go func() {
			taskErr = task()
			close(done)
		}()

		select {
		case <-done:
			return taskErr
		case <-time.After(timeout):
			return fmt.Errorf("task timeout after %v", timeout)
		}
	}

	return gp.Submit(timeoutTask)
}

// GetMetrics 获取协程池状态指标
func (gp *GoroutinePool) GetMetrics() Metrics {
	gp.mu.RLock()
	defer gp.mu.RUnlock()

	metrics := *gp.metrics
	metrics.Running = gp.pool.Running()
	metrics.Waiting = gp.pool.Waiting()
	metrics.Total = gp.pool.Cap()

	return metrics
}

// GetDetailedStatus 获取详细状态信息
func (gp *GoroutinePool) GetDetailedStatus() map[string]any {
	metrics := gp.GetMetrics()

	var memStats runtime.MemStats
	runtime.ReadMemStats(&memStats)

	return map[string]any{
		"pool_metrics": metrics,
		"system": map[string]any{
			"goroutines":   runtime.NumGoroutine(),
			"cpu_cores":    runtime.NumCPU(),
			"memory_alloc": memStats.Alloc,
			"memory_total": memStats.TotalAlloc,
		},
		"pool_config": map[string]any{
			"pool_size": gp.poolSize,
			"is_closed": gp.pool.IsClosed(),
		},
	}
}

// monitor 监控协程，定期更新状态
func (gp *GoroutinePool) monitor() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	startTime := time.Now()

	for {
		select {
		case <-ticker.C:
			gp.mu.Lock()
			gp.metrics.Uptime = time.Since(startTime)
			gp.mu.Unlock()
		}
	}
}

// PrintStatus 打印当前状态
func (gp *GoroutinePool) PrintStatus() {
	status := gp.GetDetailedStatus()

	fmt.Println("=== Global Goroutine Pool Status ===")
	fmt.Printf("Running: %d, Waiting: %d, Total: %d\n",
		status["pool_metrics"].(Metrics).Running,
		status["pool_metrics"].(Metrics).Waiting,
		status["pool_metrics"].(Metrics).Total)
	fmt.Printf("Errors: %d, Uptime: %v\n",
		status["pool_metrics"].(Metrics).Errors,
		status["pool_metrics"].(Metrics).Uptime)
	fmt.Printf("System Goroutines: %d, CPU Cores: %d\n",
		status["system"].(map[string]any)["goroutines"],
		status["system"].(map[string]any)["cpu_cores"])
	fmt.Printf("Memory Alloc: %v, Total Alloc: %v\n",
		status["system"].(map[string]any)["memory_alloc"],
		status["system"].(map[string]any)["memory_total"])
	fmt.Println("===================================")
}

// Close 关闭协程池
func (gp *GoroutinePool) Close() {
	gp.mu.Lock()
	defer gp.mu.Unlock()

	if gp.pool != nil {
		gp.pool.Release()
	}
}

// SetPoolSize 动态调整协程池大小
func (gp *GoroutinePool) SetPoolSize(newSize int) error {
	gp.mu.Lock()
	defer gp.mu.Unlock()

	if gp.pool != nil && !gp.pool.IsClosed() {
		gp.pool.Tune(newSize)
		gp.poolSize = newSize
		return nil
	}
	return fmt.Errorf("pool is closed or not initialized")
}
