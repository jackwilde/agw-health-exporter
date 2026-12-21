package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type testYAMLConfig struct {
	TestString      string            `yaml:"test_string"`
	TestInt         int               `yaml:"test_int"`
	TestBool        bool              `yaml:"test_bool"`
	TestFloat       float64           `yaml:"test_float"`
	TestStringSlice []string          `yaml:"test_string_slice"`
	TestArray       [3]int            `yaml:"test_array"`
	TestMap         map[string]string `yaml:"test_map"`
	TestNested      testYAMLNested    `yaml:"test_nested"`
	TestSlice       []testYAMLNested  `yaml:"test_slice"`
}

type testYAMLNested struct {
	TestID    int    `yaml:"test_id"`
	TestValue string `yaml:"test_value"`
}

func TestYAMLUnmarshal(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    *testYAMLConfig
		wantErr bool
	}{
		{
			name: "valid config",
			input: `---
test_string: example
test_int: 42
test_bool: true
test_float: 3.14
test_string_slice:
  - alpha
  - beta
test_array: [1, 2, 3]
test_map:
  environment: test
  application: exporter
test_nested:
  test_id: 1
  test_value: nested
test_slice:
  - test_id: 2
    test_value: first
  - test_id: 3
    test_value: second
`,
			want: &testYAMLConfig{
				TestString:      "example",
				TestInt:         42,
				TestBool:        true,
				TestFloat:       3.14,
				TestStringSlice: []string{"alpha", "beta"},
				TestArray:       [3]int{1, 2, 3},
				TestMap: map[string]string{
					"environment": "test",
					"application": "exporter",
				},
				TestNested: testYAMLNested{
					TestID:    1,
					TestValue: "nested",
				},
				TestSlice: []testYAMLNested{
					{TestID: 2, TestValue: "first"},
					{TestID: 3, TestValue: "second"},
				},
			},
		},
		{
			name:    "invalid YAML",
			input:   "test_array: [1, 2, 3",
			wantErr: true,
		},
		{
			name:    "wrong field type",
			input:   `test_int: "not_an_int"`,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := yamlUnmarshal[testYAMLConfig](strings.NewReader(tc.input))

			if (err != nil) != tc.wantErr {
				t.Fatalf("yamlUnmarshal() error = %v, wantErr %v", err, tc.wantErr)
			}

			if !tc.wantErr && !reflect.DeepEqual(got, tc.want) {
				t.Errorf("yamlUnmarshal() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func createTestFile(t *testing.T, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "secret.txt")

	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatalf("failed to create test file: %v", err)
	}

	return path
}

func TestParseValue(t *testing.T) {
	t.Setenv("TEST_ENV_VAR", "env_value")
	t.Setenv("EMPTY_ENV_VAR", "")

	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{
			name:  "literal string",
			input: "literal_value",
			want:  "literal_value",
		},
		{
			name:  "empty string",
			input: "",
			want:  "",
		},
		{
			name:  "environment variable set",
			input: "env:TEST_ENV_VAR",
			want:  "env_value",
		},
		{
			name:    "environment variable unset",
			input:   "env:UNSET_ENV_VAR",
			wantErr: true,
		},
		{
			name:    "environment variable empty",
			input:   "env:EMPTY_ENV_VAR",
			wantErr: true,
		},
		{
			name:  "file with content",
			input: "file:" + createTestFile(t, "secret_value"),
			want:  "secret_value",
		},
		{
			name:    "file empty",
			input:   "file:" + createTestFile(t, ""),
			wantErr: true,
		},
		{
			name:    "file does not exist",
			input:   "file:/nonexistent/path.txt",
			wantErr: true,
		},
		{
			name:  "file with trailing newline",
			input: "file:" + createTestFile(t, "value_with_newline\n"),
			want:  "value_with_newline",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseValue(tc.input)

			if (err != nil) != tc.wantErr {
				t.Fatalf("parseValue() error = %v, wantErr %v", err, tc.wantErr)
			}

			if got != tc.want {
				t.Errorf("parseValue() = %v, want %v", got, tc.want)
			}
		})
	}
}
