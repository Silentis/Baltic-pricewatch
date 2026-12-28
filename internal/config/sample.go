package config

const SampleAppYAML = `# Local paths are relative to the folder where pricewatch is launched.
database: data/pricewatch.jsonl
products_file: data/products.csv
reports_dir: reports
user_agent: "BalticPriceWatch/0.1 (contact: replace-with-your-email)"
request_timeout: 20s
default_delay: 1500ms
max_body_bytes: 8388608
currency: EUR
`
const SampleProductsCSV = `sku,brand,family,base_code,ean,title,category,language,finish,cylinder,backset,kit_scope,reference_price,mfr_price,price_4
`
