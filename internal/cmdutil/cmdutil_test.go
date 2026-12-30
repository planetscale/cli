package cmdutil

import (
	"testing"

	qt "github.com/frankban/quicktest"
	"vitess.io/vitess/go/mysql"
)

func TestAuthMethodForClientVersion(t *testing.T) {
	tests := []struct {
		name string
		out  string
		want mysql.AuthMethodDescription
	}{
		{"MySQL 5.7", "mysql  Ver 14.14 Distrib 5.7.44, for Linux (x86_64) using  EditLine wrapper\n", mysql.MysqlNativePassword},
		{"MySQL 8.0", "mysql  Ver 8.0.36 for Linux on x86_64 (MySQL Community Server - GPL)\n", mysql.CachingSha2Password},
		{"MySQL 8.4", "mysql  Ver 8.4.3 for macos14.7 on arm64 (Homebrew)\n", mysql.CachingSha2Password},
		{"MySQL 9", "mysql  Ver 9.1.0 for Linux on x86_64 (MySQL Community Server - GPL)\n", mysql.CachingSha2Password},
		{
			"MariaDB 12 with deprecation notice",
			"mysql: Deprecated program name. It will be removed in a future release, use '/usr/bin/mariadb' instead\n" +
				"mysql from 12.0.2-MariaDB, client 15.2 for Linux (x86_64) using readline 5.1\n",
			mysql.MysqlNativePassword,
		},
		{"MariaDB 11", "mysql from 11.4.2-MariaDB, client 15.2 for debian-linux-gnu (x86_64) using  EditLine wrapper\n", mysql.MysqlNativePassword},
		{"MariaDB 10 Distrib", "mysql  Ver 15.1 Distrib 10.11.6-MariaDB, for Linux (x86_64) using readline 5.1\n", mysql.MysqlNativePassword},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := qt.New(t)
			got, err := authMethodForClientVersion(tt.out)
			c.Assert(err, qt.IsNil)
			c.Assert(got, qt.Equals, tt.want)
		})
	}
}

func TestAuthMethodForClientVersion_Unparseable(t *testing.T) {
	for _, out := range []string{"", "mysql: unknown client\n"} {
		_, err := authMethodForClientVersion(out)
		qt.Assert(t, err, qt.ErrorMatches, `(?s)could not parse server version from: .*`)
	}
}
