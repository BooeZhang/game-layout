package service

import (
	"context"
	"fmt"
	"reflect"
	"runtime"
	"strings"
)

// getMethodName 从函数引用获取名称
func getMethodName(handler any) string {
	if handler == nil {
		return ""
	}
	v := reflect.ValueOf(handler)
	if v.Kind() != reflect.Func {
		return ""
	}
	pc := v.Pointer()
	fn := runtime.FuncForPC(pc)
	if fn == nil {
		return ""
	}
	fullName := fn.Name()
	parts := strings.Split(fullName, ".")
	if len(parts) == 0 {
		return ""
	}
	name := parts[len(parts)-1]
	if idx := strings.Index(name, "-"); idx > 0 {
		name = name[:idx]
	}
	return name
}

// ExtractMethodNameAndValidate 接受 string 或函数引用，返回方法名；必要时做签名校验。
// 若传入字符串不做反射校验（可在上层限制使用）。
func ExtractMethodNameAndValidate(method any) (string, error) {
	if method == nil {
		return "", fmt.Errorf("nil method")
	}
	switch m := method.(type) {
	case string:
		if m == "" {
			return "", fmt.Errorf("empty method name")
		}
		return m, nil
	default:
		rv := reflect.ValueOf(method)
		if rv.Kind() != reflect.Func {
			return "", fmt.Errorf("not a function kind=%s", rv.Kind())
		}
		name := getMethodName(method)
		if name == "" {
			return "", fmt.Errorf("cannot resolve function name")
		}
		if !ValidateFuncSignature(rv.Type()) {
			return "", fmt.Errorf("signature check failed for %s", name)
		}
		return name, nil
	}
}

// ValidateFuncSignature 验证 func(ctx context.Context, args *T, reply *R) error 模式
func ValidateFuncSignature(t reflect.Type) bool {
	if t.NumIn() != 3 || t.NumOut() != 1 { // ctx + args + reply ; returns error
		return false
	}
	ctxType := reflect.TypeOf((*context.Context)(nil)).Elem()
	if !t.In(0).Implements(ctxType) {
		return false
	}
	// 不强制 args/reply 具体类型; 简单检查指针或可引用复杂类型可在后续扩展
	errType := reflect.TypeOf((*error)(nil)).Elem()
	if !t.Out(0).Implements(errType) {
		return false
	}
	return true
}

// getMethodName 从方法引用中提取方法名
