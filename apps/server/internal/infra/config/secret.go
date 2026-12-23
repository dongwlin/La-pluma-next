package config

import "os"

func LookupEnv(name string) (string, bool) {
	return os.LookupEnv(name)
}
