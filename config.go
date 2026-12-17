package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"gopkg.in/yaml.v3"
	"os"
	"reflect"
	"strings"
	"time"
)

type Config struct {
	Enabled                                                                                            bool
	MinIdle, MaxIdle, MaxTotal, CreateConcurrency, Quota, Queue, Rate, Burst                           int
	AcquireTimeout, StartupTimeout, ContainerMaxIdleTime, ReplenishInterval, Idle, Life, Timeout, Wait time.Duration
	MemoryMiB, WorkMiB, Pids, MilliCPU                                                                 int64
	Output, Code                                                                                       int
}

var cfg = Config{true, 2, 5, 10, 2, 3, 4, 10, 30, 20 * time.Second, 15 * time.Second, 10 * time.Minute, 2 * time.Second, 5 * time.Minute, 30 * time.Minute, 10 * time.Second, 15 * time.Second, 256, 64, 32, 500, 1048576, 65536}

func configure() error {
	if b, e := os.ReadFile("config.yaml"); e == nil {
		if e = yaml.Unmarshal(b, &cfg); e != nil {
			return e
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	v := reflect.ValueOf(&cfg).Elem()
	for i := 0; i < v.NumField(); i++ {
		f := v.Field(i)
		key := "AB_" + strings.ToUpper(v.Type().Field(i).Name)
		if s, ok := os.LookupEnv(key); ok {
			if e := yaml.Unmarshal([]byte(s), f.Addr().Interface()); e != nil {
				return fmt.Errorf("invalid %s", key)
			}
		}
		if i > 0 && f.Int() < 1 && i != 1 {
			return fmt.Errorf("invalid %s", key)
		}
	}
	if cfg.MinIdle < 0 || cfg.MinIdle > cfg.MaxIdle || cfg.MaxIdle > cfg.MaxTotal || cfg.MaxTotal > 100 || cfg.Code > 262144 || cfg.Output > 8388608 || cfg.MemoryMiB > 8192 || cfg.WorkMiB > 4096 || cfg.MilliCPU > 16000 || cfg.Queue > 100 {
		return fmt.Errorf("invalid limits")
	}
	if !cfg.Enabled {
		cfg.MinIdle = 0
	}
	return nil
}
func id() string {
	var b [16]byte
	_, err := rand.Read(b[:])
	must(err)
	return hex.EncodeToString(b[:])
}
func env(k string) string {
	s := os.Getenv(k)
	if s == "" {
		panic("missing " + k)
	}
	return s
}
