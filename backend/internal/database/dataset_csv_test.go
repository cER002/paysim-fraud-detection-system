package database

import (
	"strings"
	"testing"
)

func TestParsePaySimCSV(t *testing.T) {
	const header = "step,type,amount,nameOrig,oldbalanceOrg,newbalanceOrig,nameDest,oldbalanceDest,newbalanceDest,isFraud,isFlaggedFraud\n"

	tests := []struct {
		name     string
		csv      string
		wantErr  bool
		wantRows []PaySimCSVRow
	}{
		{
			name:    "valid row is accepted",
			csv:     header + "1,PAYMENT,9839.64,C1231006815,170136.0,160296.36,M1979787155,0.0,0.0,0,0\n",
			wantErr: false,
			wantRows: []PaySimCSVRow{
				{
					Step:                  1,
					TypeName:              "PAYMENT",
					Amount:                9839.64,
					OriginAccountID:       "C1231006815",
					OriginBalanceOld:      170136.0,
					OriginBalanceNew:      160296.36,
					DestinationAccountID:  "M1979787155",
					DestinationBalanceOld: 0.0,
					DestinationBalanceNew: 0.0,
					IsFraud:               false,
				},
			},
		},
		{
			name:    "surrounding numeric whitespace is accepted",
			csv:     header + "1,PAYMENT, 10.25 ,C123,100.0,89.75,M456,0.0,0.0,0,0\n",
			wantErr: false,
			wantRows: []PaySimCSVRow{
				{
					Step:                  1,
					TypeName:              "PAYMENT",
					Amount:                10.25,
					OriginAccountID:       "C123",
					OriginBalanceOld:      100.0,
					OriginBalanceNew:      89.75,
					DestinationAccountID:  "M456",
					DestinationBalanceOld: 0.0,
					DestinationBalanceNew: 0.0,
					IsFraud:               false,
				},
			},
		},
		{
			name:    "header-only CSV is rejected",
			csv:     header,
			wantErr: true,
		},
		{
			name:    "E-notation balance from PaySim is accepted",
			csv:     header + "1,TRANSFER,379856.23,C1449772539,0.0,0.0,C1590550415,900180.0,1.916920493E7,0,0\n",
			wantErr: false,
			wantRows: []PaySimCSVRow{
				{
					Step:                  1,
					TypeName:              "TRANSFER",
					Amount:                379856.23,
					OriginAccountID:       "C1449772539",
					OriginBalanceOld:      0.0,
					OriginBalanceNew:      0.0,
					DestinationAccountID:  "C1590550415",
					DestinationBalanceOld: 900180.0,
					DestinationBalanceNew: 19169204.93,
					IsFraud:               false,
				},
			},
		},
		{
			name:    "negative amount is rejected",
			csv:     header + "1,PAYMENT,-10.00,C123,100.0,110.0,M456,0.0,0.0,0,0\n",
			wantErr: true,
		},
		{
			name:    "step above 2147483647 is rejected",
			csv:     header + "2147483648,CASH_OUT,50.00,C123,50.00,0.0,C456,0.0,50.00,0,0\n",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var got []PaySimCSVRow

			err := ParsePaySimCSV(strings.NewReader(tc.csv), func(rows []PaySimCSVRow) error {
				got = append(got, rows...)
				return nil
			})

			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil (rows: %+v)", got)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if len(got) != len(tc.wantRows) {
				t.Fatalf("got %d rows, want %d", len(got), len(tc.wantRows))
			}

			for i := range tc.wantRows {
				if got[i] != tc.wantRows[i] {
					t.Errorf("row %d = %+v, want %+v", i, got[i], tc.wantRows[i])
				}
			}
		})
	}
}

func TestParsePaySimCSVSendsEachRowOnce(t *testing.T) {
	const header = "step,type,amount,nameOrig,oldbalanceOrg,newbalanceOrig,nameDest,oldbalanceDest,newbalanceDest,isFraud,isFlaggedFraud\n"
	const row = "1,PAYMENT,10.00,C123,100.0,90.0,M456,0.0,0.0,0,0\n"
	want := datasetImportBatchSize + 1 // one more than a full batch

	got := 0
	err := ParsePaySimCSV(strings.NewReader(header+strings.Repeat(row, want)), func(rows []PaySimCSVRow) error {
		got += len(rows)
		return nil
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != want {
		t.Fatalf("consumed %d rows, want %d", got, want)
	}
}
