// Package integration 存放需要真实依赖（MySQL / Redis / Kafka / etcd）的集成测试。
//
// 运行方式：
//
//	make dev-up
//	make test-integration
//
// 即 go test -tags=integration ./test/integration/...
package integration
