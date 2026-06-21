package clickhouse

import (
	"strings"
	"testing"
)

func TestAnalyticsQueriesPreserveClickHouseReadModelContracts(t *testing.T) {
	tests := []struct {
		name     string
		sql      string
		required []string
	}{
		{
			name: "hotels by city",
			sql:  hotelsByCitySQL,
			required: []string{
				"FROM hotels FINAL",
				"WHERE is_deleted = 'false'",
				"toInt64(count()) AS hotelCount",
			},
		},
		{
			name: "hotel capacity",
			sql:  hotelCapacitySQL,
			required: []string{
				"FROM hotels AS h FINAL",
				"FROM rooms FINAL",
				"WHERE h.is_deleted = 'false'",
				"WHERE is_deleted = 'false'",
				"toInt64(r.roomCount) AS roomCount",
				"toInt64(r.totalCapacity) AS totalCapacity",
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			for _, clause := range test.required {
				if !strings.Contains(test.sql, clause) {
					t.Errorf("query missing required clause %q:\n%s", clause, test.sql)
				}
			}
			if strings.Contains(test.sql, "FINAL AS") {
				t.Errorf("FINAL must follow the table alias in ClickHouse syntax:\n%s", test.sql)
			}
		})
	}
}
