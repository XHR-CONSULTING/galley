# Access and roles

Galley has no accounts of its own: **a Typesense API key is the account**. Each person gets their own key, signs in by pasting it, and every request they make goes to Typesense with that key. Typesense decides what is allowed; Galley hides what the key cannot do, for comfort.

## The first sign-in

1. **Sign in with a cluster's admin key**, the `API_KEY` from the configuration. You are signed in as "Instance key", with every right. This is only to get started.
2. **Open Access, then New key.** Enter a person's email, pick a role for each cluster, optionally restrict the collections and set an expiry date.
3. **Copy the key.** It is shown once only: neither Typesense nor Galley can show it again.
4. **Send it to the person** through a password manager rather than a chat. They sign in with it, and from then on the activity log names them.
5. **Stop using the admin key** for day-to-day work, and keep it with your secrets.

## Roles

A role is a template applied when a key is created. Typesense only stores the key's actions, so once a key exists only its actions count. In the Advanced tab you can also pick the actions one by one; the form warns when they allow something dangerous, such as deleting collections.

| Role | For | Can |
|---|---|---|
| Viewer | people | read everything: collections, documents, settings, metrics |
| Curator | people | viewer, plus synonyms, curations, stopwords and presets; no document or alias write |
| Editor | people | viewer, plus documents, aliases, synonyms, curations and stopwords |
| Admin | people, applications | everything (`*`) |
| Search only | applications | `documents:search`, for a front end |
| Indexing | applications | `documents:*`, for an indexer |

Each key can have a different role on each cluster, for example editor on staging and viewer on prod. Its collections default to all of them and can be narrowed to names or patterns such as `products_.*`.

## People and applications

Galley writes who a key belongs to in its Typesense description:

| Kind | Description | Example |
|---|---|---|
| Person | `galley:user:<email>` | `galley:user:alice@example.com` |
| Application | `galley:app:<name>` | `galley:app:storefront` |
| Other | anything else | a key created outside Galley, listed as *Unidentified* |

People sign in to Galley. Application keys are for your front end, indexer or jobs; the search-only and indexing roles cannot sign in to Galley, on purpose: Galley needs a read permission such as `collections:list` to check a key.

## How signing in works

1. You paste your key.
2. On each cluster, Galley lists the keys with the admin key and finds the one starting with the same 4 characters.
3. It makes one real call with your key to prove it is valid: the prefix alone proves nothing.
4. It opens a session: an encrypted, `HttpOnly` cookie holding your key, valid for `GALLEY_SESSION_TTL` (12 hours by default).

Clusters where your key does not exist are not shown. An expired key is refused, with its expiry date.

## Changing or revoking a key

Typesense keys cannot be edited. To change someone's role, create a new key and revoke the old one.

**Revoke** deletes the key on every cluster at once, after you type the owner's name to confirm. Typesense refuses the key from that moment, and Galley ends the sessions that use it within seconds.

A lost key cannot be recovered: revoke it and create a new one.

## Scoped search keys

*Scoped search key* in Access derives a key from a search-only key, in your browser, with an embedded filter, an expiry or a cap on the number of hits. Typesense applies those limits on every search made with it, which makes it a safe key to give a front end per user or per tenant. The parent key never leaves the browser and nothing is sent to Galley.
