package generate

import (
	"fmt"

	"github.com/sqlc-dev/plugin-sdk-go/plugin"
	"github.com/sqlc-dev/plugin-sdk-go/sdk"
)

type Column struct {
	*plugin.Column

	id    int
	embed *Struct
}

func findEmbed(table *plugin.Identifier, structs []Struct, defaultSchema string) (*Struct, error) {
	schema := defaultSchema
	if table.Schema != "" {
		schema = table.Schema
	}
	for index := range structs {
		model := &structs[index]
		if table.Catalog == model.Table.Catalog && table.Name == model.Table.Name && schema == model.Table.Schema {
			return model, nil
		}
	}
	return nil, fmt.Errorf("sqlc.embed(%s): no model for table %s", table.Name, table.Name)
}

func getType(column *plugin.Column) string {
	columnType := sdk.DataType(column.Type)
	notNull := column.NotNull || column.IsArray
	unsigned := column.Unsigned

	switch columnType {
	case "varchar", "text", "char", "tinytext", "mediumtext", "longtext":
		if notNull {
			return "string"
		} else {
			return "sql.Null[string]"
		}
	case "tinyint":
		if column.Length != 1 {
			return integerType(notNull, unsigned)
		}
		if notNull {
			return "bool"
		} else {
			return "sql.Null[bool]"
		}
	case "int", "bigint", "bigint signed", "bigint unsigned", "integer", "smallint", "mediumint", "year":
		return integerType(notNull, unsigned)
	case "blob", "binary", "varbinary", "tinyblob", "mediumblob", "longblob":
		if notNull {
			return "[]byte"
		} else {
			return "sql.Null[string]"
		}
	case "double", "double precision", "real", "float":
		if notNull {
			return "float64"
		} else {
			return "sql.Null[float64]"
		}
	case "decimal", "dec", "fixed":
		if notNull {
			return "string"
		} else {
			return "sql.Null[string]"
		}
	case "date", "timestamp", "datetime", "time":
		if notNull {
			return "time.Time"
		} else {
			return "sql.Null[time.Time]"
		}
	case "boolean", "bool":
		if notNull {
			return "bool"
		} else {
			return "sql.Null[bool]"
		}
	case "enum":
		if notNull {
			return "string"
		} else {
			return "sql.Null[string]"
		}
	case "json":
		if notNull {
			return "json.RawMessage"
		} else {
			return "sql.Null[json.RawMessage]"
		}
	}

	return "any"
}

func integerType(notNull bool, unsigned bool) string {
	switch {
	case notNull && unsigned:
		return "uint64"
	case notNull:
		return "int64"
	case unsigned:
		return "sql.Null[uint64]"
	default:
		return "sql.Null[int64]"
	}
}

func normaliseEnumTypes(req *plugin.GenerateRequest) {
	enums := map[string]bool{}
	for _, schema := range req.GetCatalog().GetSchemas() {
		for _, enum := range schema.GetEnums() {
			enums[schema.GetName()+"."+enum.GetName()] = true
		}
	}
	if len(enums) == 0 {
		return
	}
	defaultSchema := req.GetCatalog().GetDefaultSchema()
	rename := func(column *plugin.Column) {
		if column == nil || column.GetType() == nil {
			return
		}
		schema := column.GetType().GetSchema()
		if schema == "" {
			schema = defaultSchema
		}
		if enums[schema+"."+column.GetType().GetName()] {
			column.Type = &plugin.Identifier{Name: "enum"}
		}
	}
	for _, schema := range req.GetCatalog().GetSchemas() {
		for _, table := range schema.GetTables() {
			for _, column := range table.GetColumns() {
				rename(column)
			}
		}
	}
	for _, query := range req.GetQueries() {
		for _, column := range query.GetColumns() {
			rename(column)
		}
		for _, parameter := range query.GetParams() {
			rename(parameter.GetColumn())
		}
	}
}

func getColumnName(c *plugin.Column, pos int) string {
	if c.Name != "" {
		return c.Name
	}
	return fmt.Sprintf("column_%d", pos+1)
}

func columnsToStruct(options *Options, name string, columns []Column, useID bool) (*Struct, error) {
	gs := Struct{
		Name: name,
	}
	seen := map[string][]int{}
	suffixes := map[int]int{}
	for i, column := range columns {
		var fieldName, variableName string
		if column.embed != nil {
			fieldName = column.embed.Name
			variableName = lowerFirstWord(fieldName)
		} else {
			columnName := getColumnName(column.Column, i)
			fieldName = getIdentifierName(columnName, options)
			variableName = getVariableName(columnName, options)
		}
		baseFieldName := fieldName
		suffix := 0

		if o, ok := suffixes[column.id]; ok && useID {
			suffix = o
		} else if v := len(seen[baseFieldName]); v > 0 && !column.IsNamedParam {
			suffix = v + 1
		}

		suffixes[column.id] = suffix
		if suffix > 0 {
			fieldName = fmt.Sprintf("%s_%d", fieldName, suffix)
			variableName = fmt.Sprintf("%s_%d", variableName, suffix)
		}

		f := Field{
			Name:         fieldName,
			VariableName: variableName,
			Column:       column.Column,
			Nullable:     !column.NotNull,
		}
		if column.embed != nil {
			f.Type = column.embed.Name
			f.EmbedFields = column.embed.Fields
			f.Nullable = false
		} else {
			f.Type = getGoType(column.Column)
		}

		gs.Fields = append(gs.Fields, f)
		if _, found := seen[baseFieldName]; !found {
			seen[baseFieldName] = []int{i}
		} else {
			seen[baseFieldName] = append(seen[baseFieldName], i)
		}
	}

	for i, field := range gs.Fields {
		if len(seen[field.Name]) > 1 && field.Type == "any" {
			for _, j := range seen[field.Name] {
				if i == j {
					continue
				}
				otherField := gs.Fields[j]
				if otherField.Type != field.Type {
					field.Type = otherField.Type
				}
				gs.Fields[i] = field
			}
		}
	}

	err := checkIncompatibleFieldTypes(gs.Fields)
	if err != nil {
		return nil, err
	}

	return &gs, nil
}
