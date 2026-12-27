package service

import (
	"testing"

	"github.com/opencharly/sdk/plugintest"
)

func TestTheSchemaTakesANameAndWhatTheServiceDoes(t *testing.T) {
	plugintest.Schema(t, map[string]map[string]bool{"#ServiceCheck": {
		`{"name":"sshd"}`: true,
		`{"name":"sshd","present":false,"enabled":false}`:                             true,
		`{"name":"sshd","scope":"user"}`:                                              true,
		`{"name":"sshd","scope":"system","none_failed":true,"ignore":["getty@tty1"]}`: true,
		`{"name":"sshd","scope":"global"}`:                                            false,
		`{"name":"sshd","ignore":["getty@tty1"]}`:                                     false,
		`{"name":"sshd","none_failed":false,"ignore":["getty@tty1"]}`:                 false,
		`{"name":"sshd","enabled":"yes"}`:                                             false,
		`{"name":"sshd","none_failed":true,"ignore":"getty.*"}`:                       false,
		`{"name":"getty@tty1"}`:                                                       true,
		`{"name":""}`:                                                                 false,
		`{"none_failed":true}`:                                                        false,
		`"sshd"`:                                                                      false,
		`{"name":"sshd","phase":"ready"}`:                                             false,
		`{"service":{"name":"sshd"}}`:                                                 false,
	}})
}
