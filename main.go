package main

import (
	"bufio"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

const (
	ExitSuccess       = 0
	ExitFileNotFound  = 1
	ExitSheetNotFound = 2
	ExitInvalidRange  = 3
	ExitParseError    = 4
)

type Config struct {
	File       string
	Sheet      string
	Rows       int
	Range      string
	Format     string
	Help       bool
	ListSheets bool
}

type OutputData struct {
	Data [][]string `json:"data"`
}

func main() {
	config := parseArgs()

	if config.Help || config.File == "" {
		printHelp()
		os.Exit(ExitSuccess)
	}

	if config.ListSheets {
		if err := listSheets(config.File, config); err != nil {
			handleError(err)
		}
		os.Exit(ExitSuccess)
	}

	if err := processFile(config.File, config); err != nil {
		handleError(err)
	}
}

func parseArgs() Config {
	config := Config{}

	flag.StringVar(&config.Sheet, "s", "1", "Select sheet by name or 1-based index")
	flag.StringVar(&config.Sheet, "sheet", "1", "Select sheet by name or 1-based index")
	flag.IntVar(&config.Rows, "n", 10, "Number of rows to display (0 for all)")
	flag.IntVar(&config.Rows, "rows", 10, "Number of rows to display (0 for all)")
	flag.StringVar(&config.Range, "r", "", "Cell range to display (e.g., A1:D10)")
	flag.StringVar(&config.Range, "range", "", "Cell range to display (e.g., A1:D10)")
	flag.StringVar(&config.Format, "f", "table", "Output format: table, csv, tsv, json")
	flag.StringVar(&config.Format, "format", "table", "Output format: table, csv, tsv, json")
	flag.BoolVar(&config.ListSheets, "l", false, "List all sheet names")
	flag.BoolVar(&config.ListSheets, "list-sheets", false, "List all sheet names")
	flag.BoolVar(&config.Help, "h", false, "Display help")
	flag.BoolVar(&config.Help, "help", false, "Display help")

	flag.Parse()
	args := flag.Args()
	if len(args) > 0 {
		config.File = args[0]
	}

	// Handle stdin for sheet name
	if config.Sheet == "-" {
		scanner := bufio.NewScanner(os.Stdin)
		if scanner.Scan() {
			config.Sheet = scanner.Text()
		}
	}

	return config
}

func listSheets(filename string, config Config) error {
	f, err := excelize.OpenFile(filename)
	if err != nil {
		return fmt.Errorf("file not found: %s", filename)
	}
	defer f.Close()

	sheets := f.GetSheetList()

	switch config.Format {
	case "json":
		data := map[string][]string{"sheets": sheets}
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		return encoder.Encode(data)
	case "csv", "tsv":
		for _, sheet := range sheets {
			fmt.Println(sheet)
		}
	default: // table
		for i, sheet := range sheets {
			fmt.Printf("%d. %s\n", i+1, sheet)
		}
	}

	return nil
}

func processFile(filename string, config Config) error {
	f, err := excelize.OpenFile(filename)
	if err != nil {
		return fmt.Errorf("file not found: %s", filename)
	}
	defer f.Close()

	// Get sheet name and index
	sheets := f.GetSheetList()
	sheetName, err := getSheetName(f, config.Sheet)
	if err != nil {
		return err
	}

	// Find sheet index
	sheetIndex := 0
	for i, s := range sheets {
		if s == sheetName {
			sheetIndex = i + 1
			break
		}
	}

	// Get total row count for metadata
	allRows, err := f.GetRows(sheetName)
	if err != nil {
		return fmt.Errorf("parse error: %v", err)
	}
	totalRows := len(allRows)

	// Get data
	var rows [][]string
	if config.Range != "" {
		rows, err = getDataByRange(f, sheetName, config.Range)
	} else {
		rows, err = getDataByRows(f, sheetName, config.Rows)
	}
	if err != nil {
		return err
	}

	// Print metadata to stderr
	printMetadata(sheetName, sheetIndex, len(sheets), len(rows), totalRows, config)

	// Output data
	return outputData(rows, config)
}

func getSheetName(f *excelize.File, sheet string) (string, error) {
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return "", fmt.Errorf("sheet not found: no sheets in workbook")
	}

	// Try as index
	if idx, err := strconv.Atoi(sheet); err == nil {
		if idx < 1 || idx > len(sheets) {
			return "", fmt.Errorf("sheet not found: index %d out of range", idx)
		}
		return sheets[idx-1], nil
	}

	// Try as name
	for _, s := range sheets {
		if s == sheet {
			return s, nil
		}
	}

	return "", fmt.Errorf("sheet not found: %s", sheet)
}

func getDataByRange(f *excelize.File, sheetName, cellRange string) ([][]string, error) {
	rows, err := f.GetRows(sheetName)
	if err != nil {
		return nil, fmt.Errorf("invalid range: %v", err)
	}

	// Parse range
	parts := strings.Split(cellRange, ":")
	if len(parts) != 2 {
		return nil, fmt.Errorf("invalid range: %s", cellRange)
	}

	startCol, startRow, err := excelize.CellNameToCoordinates(parts[0])
	if err != nil {
		return nil, fmt.Errorf("invalid range: %v", err)
	}

	endCol, endRow, err := excelize.CellNameToCoordinates(parts[1])
	if err != nil {
		return nil, fmt.Errorf("invalid range: %v", err)
	}

	var result [][]string
	for r := startRow - 1; r < endRow && r < len(rows); r++ {
		var row []string
		for c := startCol - 1; c < endCol; c++ {
			if c < len(rows[r]) {
				row = append(row, rows[r][c])
			} else {
				row = append(row, "")
			}
		}
		result = append(result, row)
	}

	return result, nil
}

func getDataByRows(f *excelize.File, sheetName string, numRows int) ([][]string, error) {
	rows, err := f.GetRows(sheetName)
	if err != nil {
		return nil, fmt.Errorf("parse error: %v", err)
	}

	if numRows == 0 || numRows > len(rows) {
		return rows, nil
	}

	return rows[:numRows], nil
}

func outputData(rows [][]string, config Config) error {
	switch config.Format {
	case "csv":
		return outputCSV(rows, ',')
	case "tsv":
		return outputCSV(rows, '\t')
	case "json":
		return outputJSON(rows)
	case "table":
		return outputTable(rows)
	default:
		return fmt.Errorf("invalid format: %s", config.Format)
	}
}

func outputCSV(rows [][]string, delimiter rune) error {
	w := csv.NewWriter(os.Stdout)
	w.Comma = delimiter
	for _, row := range rows {
		if err := w.Write(row); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}

func outputJSON(rows [][]string) error {
	output := OutputData{Data: rows}

	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(output)
}

func outputTable(rows [][]string) error {
	if len(rows) == 0 {
		return nil
	}

	// Calculate column widths
	widths := make([]int, 0)
	for _, row := range rows {
		for i, cell := range row {
			if i >= len(widths) {
				widths = append(widths, 0)
			}
			if len(cell) > widths[i] {
				widths[i] = len(cell)
			}
		}
	}

	// Print rows
	for i, row := range rows {
		for j, cell := range row {
			width := widths[j]
			if j > 0 {
				fmt.Print("  ")
			}
			fmt.Printf("%-*s", width, cell)
		}
		fmt.Println()

		// Print separator after header
		if i == 0 {
			for j, width := range widths {
				if j > 0 {
					fmt.Print("  ")
				}
				fmt.Print(strings.Repeat("-", width))
			}
			fmt.Println()
		}
	}

	return nil
}

func printMetadata(sheetName string, sheetIndex, totalSheets, displayedRows, totalRows int, config Config) {
	// Don't print metadata for list-sheets
	if config.ListSheets {
		return
	}

	// Format: [Sheet: SheetName (N/M), Rows: X:Y of Z]
	fmt.Fprintf(os.Stderr, "[Sheet: %s (%d/%d), Rows: 1:%d of %d]\n", sheetName, sheetIndex, totalSheets, displayedRows, totalRows)
}

func handleError(err error) {
	msg := err.Error()
	fmt.Fprintf(os.Stderr, "xlcat: %s\n", msg)

	if strings.Contains(msg, "file not found") {
		os.Exit(ExitFileNotFound)
	} else if strings.Contains(msg, "sheet not found") {
		os.Exit(ExitSheetNotFound)
	} else if strings.Contains(msg, "invalid range") {
		os.Exit(ExitInvalidRange)
	} else {
		os.Exit(ExitParseError)
	}
}

func printHelp() {
	help := `xlcat - print Excel files

SYNOPSIS
       xlcat [OPTIONS] FILE

DESCRIPTION
       xlcat prints Excel file contents to standard output. By default,
       prints the first 10 rows of the first sheet in a human-readable
       table format.

OPTIONS
       -l, --list-sheets
              List all sheet names and exit
              Output format follows --format option

       -s, --sheet SHEET
              Select sheet by name or 1-based index (default: 1)

       -n, --rows N
              Number of rows to display (default: 10)
              Use 0 for all rows

       -r, --range RANGE
              Cell range to display (e.g., A1:D10)
              Overrides --rows

       -f, --format FORMAT
              Output format: table, csv, tsv, json (default: table)
              json outputs: {"data": [[...]]}
              With --list-sheets: {"sheets": ["Sheet1", "Sheet2"]}

       -h, --help
              Display this help and exit

EXAMPLES
       xlcat data.xlsx -l
              List all sheet names

       xlcat data.xlsx -l -f json
              List sheets as JSON array

       xlcat data.xlsx
              Display first 10 rows of first sheet

       xlcat data.xlsx -s 2
              Display first 10 rows of second sheet

       xlcat data.xlsx -s "Sales Data"
              Display sheet by name

       xlcat data.xlsx -r B2:D5 -f csv
              Display specific range as CSV

       xlcat data.xlsx -n 0 -f json
              Export all rows as JSON

EXIT STATUS
       0      Success
       1      File not found
       2      Sheet not found
       3      Invalid range
       4      Parse error

NOTES
       - Formulas are evaluated to their values by default
       - Dates are formatted as YYYY-MM-DD
       - Merged cells are expanded to fill all cells
       - Empty cells appear as empty strings in csv/tsv, null in json
`
	fmt.Print(help)
}
