// Package integration 存放跨层的集成测试：真实 PostgreSQL、真实路由、假模型。
//
// 这些用例把接口契约、落库状态与计费流水放在一起验证：一侧是 HTTP 请求，
// 另一侧是库里的行。约定写在 docs/tech-specs/lunyu-0-tech-spec.md §5 与
// docs/prd.md 附录 C，断言以那两处为准。
package integration
