package storage

import (
	"errors"
	"testing"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{errors.New("dial tcp 192.168.0.176:30306: connectex: No connection could be made"), "端口不可达"},
		{errors.New("Error 1045 (28000): Access denied for user 'root'@'10.0.0.1' (using password: YES)"), "认证失败"},
		{errors.New("Error 1049 (42000): Unknown database 'missing'"), "库不存在"},
		{errors.New("ERR DB index is out of range"), "Redis DB 不可用"},
		{errors.New("dial tcp 192.168.0.170:30379: i/o timeout"), "端口不可达"},
		{errors.New("NOAUTH Authentication required."), "认证失败"},
	}
	for _, c := range cases {
		if got := Classify(c.err); got != c.want {
			t.Fatalf("%q: got %s want %s", c.err, got, c.want)
		}
	}
}
