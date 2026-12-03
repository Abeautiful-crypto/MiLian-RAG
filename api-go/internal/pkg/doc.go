// Package pkg 聚合通用基础能力：统一响应、错误码、鉴权上下文、JWT、配置、日志、数据库连接。
//
// 子包划分：
//   - response  统一响应结构 {code,message,data,request_id}
//   - errcode   业务错误码与 HTTP 映射
//   - auth      请求身份上下文
//   - jwtx      JWT 签发与校验
//   - config    YAML + 环境变量配置
//   - logger    结构化 JSON 日志
//   - database  MySQL / Redis 连接池
//
// 本文件仅用于固定包名与目录说明。
package pkg
