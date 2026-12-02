package school

import "time"

type debugLogger func(format string, args ...any)

func (log debugLogger) log(format string, args ...any) {
	if log != nil {
		log(format, args...)
	}
}

func (log debugLogger) withStep(name string, fn func() error) error {
	if log == nil {
		return fn()
	}
	start := time.Now()
	log("start %s", name)
	defer func() {
		log("done %s (%s)", name, time.Since(start).Round(time.Millisecond))
	}()
	return fn()
}
