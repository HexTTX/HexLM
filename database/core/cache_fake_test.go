package core

import (
	"errors"
	"time"
)

// testCache is an in-memory cache backend that also records which keys were deleted.
type testCache struct {
	values  map[string]string
	deleted []string
}

func (c *testCache) Get(key string) (string, error) {
	if value, ok := c.values[key]; ok {
		return value, nil
	}
	return "", errors.New("cache miss")
}

func (c *testCache) Set(key string, value string, _ time.Duration) error {
	c.values[key] = value
	return nil
}

func (c *testCache) Delete(key string) error {
	delete(c.values, key)
	c.deleted = append(c.deleted, key)
	return nil
}
