# Payments (TODO)

**Status: not built.** No payment provider is chosen, and the app takes no payments yet. Associations' shops exist (`listings`, see [api.md](api.md#shop)); their **Buy** button is disabled and marked "Coming soon" until this is done. Search the code for `TODO(payments)`.

## What it is for

Associations will offer the items they receive to members at a very low price. The price works like a donation that funds the association, not like a sale for profit. The member pays in the app, then picks the item up from the association.

## What is decided

- Money flows one way: a member who buys from an association's shop pays that association. Donating is always free: associations never pay members for the items they give, and a donation (`matches`) has no price.
- Payment happens in the app, not in cash at pickup.
- Prices are in Mexican pesos (MXN) to start.
- The provider is added later, behind one small interface, so the shop can be built and tested first.

## What is still open

1. **Provider.** Mercado Pago is the likely choice in Mexico: it takes cards, OXXO cash payments and SPEI transfers. Stripe also works in Mexico.
2. **Who receives the money.**
   - Each association could connect its own provider account and be paid directly, through Mercado Pago Marketplace or Stripe Connect. Then the platform never holds the money.
   - Or the platform could collect payments and pay associations out. That carries legal and tax duties, so ask an accountant first.
3. **Fees.** Whether the provider's fee comes out of the price or is added on top.
4. **Refunds and cancellations.** What happens when a member pays but the item is gone or never picked up.

## Planned shape

Built on the association shop's `listings`:

- An `orders` table: buyer, listing, quantity, amount in cents, currency, status, and the provider's checkout and payment ids.
- Order statuses: `pending_payment` → `paid` → `ready_for_pickup` → `completed`, or `cancelled` / `refunded`.
- Stock is reserved while an order waits for payment, and released if the payment expires.
- A `Payments` interface in the Go API with two methods:
  - create a checkout for an order and return the provider's URL;
  - check a webhook's signature and turn it into a payment status.
- A webhook endpoint that marks orders paid. The order is never marked paid on the strength of the browser coming back from checkout.
- A fake provider for local development and tests, which confirms every payment at once, so no keys are needed.
- Configuration through environment variables, for example `PAYMENTS_PROVIDER`, `PAYMENTS_ACCESS_TOKEN` and `PAYMENTS_WEBHOOK_SECRET`. Secrets are never logged: the logging redaction already covers keys containing `token` and `secret`.
