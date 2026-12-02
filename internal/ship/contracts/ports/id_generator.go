package ports

// IDGenerator 为业务对象生成唯一标识符。
type IDGenerator interface {
	// NewID 生成一个新的全局唯一字符串标识；熵源异常时返回错误。
	NewID() (string, error)
}
