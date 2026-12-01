# Commerce, pricing, and performance API

All endpoints are under `/api/v1` and require a bearer access token. Product
catalog records belong to one owner and can include localized text, variants,
inventory, tax, shipping, identifiers, images, attributes, SEO, and metadata.
Money uses decimal-safe persistence and is returned as `{ "amount": 12.50,
"currency": "TZS" }`; amounts support up to eight fractional digits.

The product price is the shared base price. A shop or store may have one
base-product price override; variants keep their own catalog prices and do not
receive location overrides. A sale without a location override uses the
product's base price.
Location product listings keep `price` as the shared base price and include
`locationPrice` when an override exists plus `effectivePrice` for the value
used at that location.

## Products and price control

| Method | Endpoint | Purpose |
| --- | --- | --- |
| `POST` | `/products` | Owner creates a shared catalog product. |
| `GET` | `/products` | Owner lists the product catalog, including drafts and archived products. |
| `PATCH` | `/products/{productId}` | Owner updates product fields and optionally replaces its variant set. |
| `DELETE` | `/products/{productId}` | Owner archives a product without deleting sale history. |
| `GET` | `/shops/{shopId}/products` | List catalog and shop-specific prices. |
| `GET` | `/stores/{storeId}/products` | List catalog and store-specific prices. |
| `PUT` | `/shops/{shopId}/products/{productId}/price` | Owner sets price immediately; authorized staff submit a price request. |
| `PUT` | `/stores/{storeId}/products/{productId}/price` | Same behavior for a store. |
| `GET` | `/shops/{shopId}/products/{productId}/price-history` | Owner reviews audited price changes. |
| `GET` | `/stores/{storeId}/products/{productId}/price-history` | Same history for a store. |
| `GET`, `PUT`, `DELETE` | `/shops/{shopId}/products/{productId}/price-access[/{userId}]` | Owner lists, grants, or revokes the exact staff/product/shop price grant. |
| `GET`, `PUT`, `DELETE` | `/stores/{storeId}/products/{productId}/price-access[/{userId}]` | Same behavior for a store. |
| `GET` | `/price-requests?status=pending` | Owner lists price requests; `status` may be `pending`, `approved`, or `rejected`. |
| `PATCH` | `/price-requests/{requestId}` | Owner approves or rejects with `{"approved": true, "note": "..."}`. |

For staff price changes, both gates must be satisfied: the staff member's role
must have the location-level `products.price.update` permission, and the owner
must grant that person access to the specific product and location. The price
does not change until the owner approves. A staff member can have only one
pending request for a given product/location. Price history records the
requester and approver.

Product creation accepts the catalog model fields, excluding server-managed
`id` and `audit`. For example:

```json
{
  "sku": "TEA-001",
  "slug": "black-tea",
  "name": {"en": "Black tea", "sw": "Chai nyeusi"},
  "description": {"en": "Loose-leaf black tea"},
  "status": "active",
  "type": "physical",
  "price": {"amount": 12000, "currency": "TZS"},
  "partialPayment": {
    "enabled": false,
    "fulfillment": "after_paid_in_full"
  },
  "categoryIds": [],
  "tags": ["tea"],
  "images": [],
  "attributes": [],
  "variants": [],
  "inventory": {
    "quantityOnHand": 20,
    "quantityReserved": 0,
    "trackQuantity": true,
    "allowBackorder": false
  },
  "tax": {"taxable": false},
  "shipping": {"requiresShipping": true}
}
```

`status` is `draft`, `active`, or `archived`; `type` is `physical`,
`digital`, or `service`. When enabled, inventory tracking prevents sales above
available stock unless backorders are enabled. Variant prices must use the
same currency as the product base price. A location price update uses:

```json
{"price":{"amount":12500.50,"currency":"TZS"}}
```

Legacy scalar product names/descriptions migrate to the neutral `und` locale.
Existing shop/store prices are retained as TZS overrides. Since the old schema
had no canonical product price, migrated base prices start at `0 TZS`; owners
can set each base price without altering existing location overrides.

Role permissions remain manageable with the existing
`PUT /shops/{shopId}/roles/{role}/permissions` and
`PUT /stores/{storeId}/roles/{role}/permissions` endpoints. For example:

```json
{"permissions":[{"name":"products.price.update"}]}
```

## Sales and staff transfers

| Method | Endpoint | Purpose |
| --- | --- | --- |
| `POST` | `/shops/{shopId}/sales` | Record a sale using product IDs and quantities. |
| `POST` | `/stores/{storeId}/sales` | Record a store sale. |
| `POST` | `/users/{userId}/transfer` | Owner transfers a staff assignment. |

A sale request uses the location's current prices; callers cannot override
prices. `variantId` is optional; when present, the variant's base price is used
and no location override is applied:

```json
{"items":[{"productId":"PRODUCT_UUID","quantity":2}]}
```

Transfers identify both locations and can optionally specify a compatible
target role (`SHOP_KEEPER`, `STORE_KEEPER`, or `MANAGER`):

```json
{
  "fromType":"shop",
  "fromLocationId":"SOURCE_UUID",
  "toType":"store",
  "toLocationId":"DESTINATION_UUID",
  "toRole":"STORE_KEEPER"
}
```

The source assignment is removed and the destination assignment plus transfer
audit record are written atomically. Source-location product price grants are
revoked and the staff member's pending price requests are rejected as part of
the transfer.

## Performance and product reports

| Method | Endpoint | Purpose |
| --- | --- | --- |
| `GET` | `/me/performance?period=today` | Authenticated keeper views their own performance. |
| `GET` | `/users/{userId}/performance?period=week` | Owner views an individual staff member's performance. |
| `GET` | `/reports/performance?period=week` | Owner views keeper and product rankings, totals, and best performers. |
| `GET` | `/shops/{shopId}/reports/products?period=month` | Shop totals, keeper rankings, best-selling and most-frequently-sold products. |
| `GET` | `/stores/{storeId}/reports/products?period=90days` | Same report for a store. |

Revenue totals are reported in `revenueByCurrency` arrays, so the API never
adds unlike currencies together. Keeper rankings are ordered by completed sale
count and then units sold; `revenueByCurrency` is available for comparison.

Supported periods are `today`, `3days`, `week`, `month` (the trailing 30
calendar days), and `90days`; all boundaries use UTC. Best-selling products are
ranked by units sold. Most-frequently-sold products are ranked by distinct
sales containing that product.
