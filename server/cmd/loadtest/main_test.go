package main

import "testing"

func TestRejectsNonTestTargets(t *testing.T) {
	base := map[string]string{"LG_TEST_MYSQL_ADDR": "127.0.0.1:3399", "LG_TEST_MYSQL_DB": "lg_loadtest", "LG_TEST_MYSQL_USER": "root"}
	with := func(k, v string) func(string) string {
		return func(key string) string {
			if key == k {
				return v
			}
			return base[key]
		}
	}
	if _, err := testConfig(with("", "")); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{
		"LG_TEST_MYSQL_DB":   "live-game",
		"LG_TEST_MYSQL_ADDR": "192.168.0.176:30306",
		"LG_TEST_REDIS_ADDR": "192.168.0.170:30379",
		"MYSQL_ADDR":         "127.0.0.1:3399",
	} {
		if _, err := testConfig(with(k, v)); err == nil {
			t.Fatalf("%s=%s should be rejected", k, v)
		}
	}
	if _, err := testConfig(with("LG_TEST_MYSQL_DB", "prod_test")); err == nil {
		t.Fatal("prod should be rejected")
	}
}
