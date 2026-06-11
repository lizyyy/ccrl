package config

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"github.com/dtm-labs/dtm/client/dtmcli/dtmimp"
	"github.com/dtm-labs/logger"
)

func loadFromEnv(prefix string, conf interface{}) {
	rv := reflect.ValueOf(conf)
	dtmimp.PanicIf(rv.Kind() != reflect.Ptr || rv.IsNil(),
		fmt.Errorf("should be a valid pointer, but %s found", reflect.TypeOf(conf).Name()))
	loadFromEnvInner(prefix, rv.Elem(), "")
}

func loadFromEnvInner(prefix string, conf reflect.Value, defaultValue string) {
	kind := conf.Kind()
	switch kind {
	case reflect.Struct:
		t := conf.Type()
		for i := 0; i < t.NumField(); i++ {
			tag := t.Field(i).Tag
			loadFromEnvInner(prefix+"_"+tag.Get("yaml"), conf.Field(i), tag.Get("default"))
		}
	case reflect.String:
		envKey := toUnderscoreUpper(prefix)
		str, ok := os.LookupEnv(envKey)
		if !ok {
			str = defaultValue
		}
		conf.Set(reflect.ValueOf(str))
	case reflect.Int64:
		envKey := toUnderscoreUpper(prefix)
		str, ok := os.LookupEnv(envKey)
		if !ok {
			str = defaultValue
		}
		if str == "" {
			str = "0"
		}
		v, err := strconv.ParseInt(str, 10, 64)
		if err != nil {
			logger.Errorf("invalid int64 value '%s' for env %s, falling back to default '%s'", str, envKey, defaultValue)
			v, _ = strconv.ParseInt(defaultValue, 10, 64)
		}
		conf.Set(reflect.ValueOf(v))
	default:
		panic(fmt.Errorf("unsupported type: %s", conf.Type().Name()))
	}
}

func toUnderscoreUpper(key string) string {
	key = strings.Trim(key, "_")
	matchLastCap := regexp.MustCompile("([A-Z])([A-Z][a-z])")
	s2 := matchLastCap.ReplaceAllString(key, "${1}_${2}")

	matchFirstCap := regexp.MustCompile("([a-z])([A-Z]+)")
	s2 = matchFirstCap.ReplaceAllString(s2, "${1}_${2}")
	// logger.Infof("loading from env: %s", strings.ToUpper(s2))
	return strings.ToUpper(s2)
}

func checkConfig(conf *Type) error {
	if conf.RetryInterval < 10 {
		return errors.New("RetryInterval should not be less than 10")
	}
	if conf.TimeoutToFail < conf.RetryInterval {
		return errors.New("TimeoutToFail should not be less than RetryInterval")
	}
	switch conf.Store.Driver {
	case BoltDb:
		return nil
	case Mysql, Postgres:
		if conf.Store.Host == "" {
			return errors.New("Db host not valid ")
		}
		if conf.Store.Port == 0 {
			return errors.New("Db port not valid ")
		}
		if conf.Store.User == "" {
			return errors.New("Db user not valid ")
		}
		if conf.Store.Schema == "" {
			return errors.New("Postgres schema not valid")
		}
	case Redis:
		if conf.Store.Host == "" {
			return errors.New("Redis host not valid")
		}
		if conf.Store.Port == 0 {
			return errors.New("Redis port not valid")
		}
	}
	return nil
}
