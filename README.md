# AnyPart Taxonomy

Shared building blocks for describing parts: measures and units, makers, and part-number rules.
AnyPart and its catalog both use this module, so a value, maker or part number reads the same
everywhere.

## Contents

- `data/measures.json`: measures (Resistance, Length, Temperature…), their units, spellings and
  conversions to each measure's base unit.
- `data/makers.json`: makers with their other spellings, former names and divisions, and Wikidata
  items. A company bought by another stays a maker of its own.
- `data/categories`: AnyPart's starter category tree, one file per top-level category, and
  `data/fields.json`, the fields the categories link: their types, units and choice values. A
  category lists the fields its parts carry and how each is used; its children inherit them.
- `value`: reads and writes values such as `4k7`, `100nF`, `-40 to 85°C` or `1/4W 5%` as exact
  decimals in the base unit, and converts between units.
- `category`: loads the categories and fields into typed values and checks them: every link names
  a known field, narrowed values exist, composed fields name fields the category has, units belong
  to a measure, keys are unique, and renamed categories point at a category that exists.
- `numfield`: reads and shows what is typed into a number field: its unit, the unit a bare number
  means there, counts written with a word (40P, Four channels), and the wording a value was written in.
- `composed`: computes a composed field from a template naming other fields, such as
  `{thread-size}×{length}`.
- `fieldmap`: maps a seller's category and parameters onto categories, fields and values by a
  table of rules.
- `maker`: finds the maker a name stands for, however it is spelled.
- `partnumber`: normalizes part numbers and groups packaging variants.

`value/testdata/cases.json` holds the reading cases. Any reader of these values, in any language,
should pass them.

## Development

```
make check
```

## License

Apache License 2.0. See `LICENSE` and `NOTICE`.
