---
kalka_kind: domain
kalka_id: 3f9c2a71-5d0e-4b8a-9e16-c47d20b58a93
kalka_domain: loans
kalka_team: lending
kalka_owner: dana@example.org
kalka_version: 2
---

# Loans

The shared language of a lending library's loans desk, and what must always hold. Its review log shows an adoption: the online renewals plan proposed N1 when it was approved, the owner adopted it as I7, and version 2 carries it. Version 1 is kept in `.kalka/snapshots/`, as a team folder keeps released versions, so the plans pinning `lending/loans@v1` still read it.

## Glossary

```glossary v2
term member: Someone with a library card, who may borrow copies
  form members
  alias patron
  alias patrons

term copy: One physical item of a title, with its own barcode
  form copies

term loan: One copy lent to one member, from the day it leaves the desk until it is returned
  form loans
  alias borrowing
  alias borrowings

term due date: The day a loan ends unless it is renewed
  form due dates

term renewal: Moving a loan's due date on by one loan period, without the copy coming back
  form renewals
  alias extension
  alias extensions
  see hold

term hold: A member's place in the queue for a title; the next copy returned is kept for the first hold
  form holds
  alias reservation
  alias reservations

term title: A book, film or other work the library holds, of which it has one or more copies
  form titles
  see copy

term overdue loan: A loan whose due date has passed and whose copy is not back
  form overdue loans
  alias late loan
  alias late loans
  see due date

term notice: A message the library sends a member about a loan or a hold
  form notices
  alias notification
  alias notifications
```

## Invariants

```invariants v2
invariant I1: A copy is on at most one loan at a time
  why the barcode names the copy; two loans of one copy mean one of them is wrong
  verified-by Test: the desk refuses to lend a copy already on loan

invariant I2: A loan is renewed at most twice
  why other members wait for popular titles; two renewals keep a loan under nine weeks
  verified-by Test: the third renewal is refused

invariant I3: A loan is not renewed while another member has a hold on its title
  why a hold is a promise to the next member
  verified-by Test: renewal with a waiting hold is refused

invariant I4: A member has at most ten loans
  verified-by Reviewer: the desk report lists no member over ten

invariant I5: A member with an overdue loan cannot borrow another copy
  why the copy that is out is waiting for someone else
  verified-by Test: lending to a member with an overdue loan is refused

invariant I6: A member gets at most one notice a day about the same loan
  why a daily stream of messages is read as noise and the next one is ignored
  verified-by Test: two runs of the reminder job on one day send one notice

invariant I7: An online renewal and a desk renewal of the same loan give the same due date
  verified-by Test: renew from the account page and at the desk, compare
```

## Parts

- **Desk**: lending, return and renewal at the counter.
- **Catalogue**: titles and copies. Knows nothing about members.
- **Notices**: the messages members get about due dates and holds.

## Review log

### release · dana@example.org · 2026-11-10T09:00:00Z · § · rev:38341f94 · id:3aabe312d4d4b56425f32256c5068b7f · sig:Ao7Gb7b9nltjOxAuAOIXvU_cn2lVD7NxaerubU_R-dQHwN3Ep1hioaKnoAxMGu5Mby6QjiEXeOdmFjjnIv9iDA
v1 · plan:388d2302d3eaba9c2e52b0b643eaae1670a0eba65890eb5c2f76ba08a435accd · owner:dana@example.org

### proposal · olga@example.org · 2026-11-13T15:00:01Z · § · rev:38341f94 · id:40f9dbdebb0dface1d4eb431a4da2648 · sig:4R8jyxYXfzuGzu-fhmBB5qVtuZ4AdKbeM0WTF-5RF9TjdaaIScGx4T4JG5zKHqbFBd2vI9hGEuF3JfhW9wuDBg
proposal · target:loans · source:lending/a62e0f14-9b3c-4d71-8f25-1c0e7b94d6a8@v1 · plan:1a45f1a4af87fe9a993523a3d280f99408729f151afa07d1af1c9fa418cb925c
item · invariant · N1 · new · hash:d028feb2b1af2d12
    invariant N1: An online renewal and a desk renewal of the same loan give the same due date
      verified-by Test: renew from the account page and at the desk, compare

### decision · dana@example.org · 2026-11-14T11:00:00Z · § · rev:38341f94 · id:f464549885a98b5c18a4b6fa4e483e30 · sig:CGeAD1FGBwEg18SOX8vG2k0czPJYWfFmMhq1Eido72kLCXuxcc1D2ttUp-KsB7VuoDU_lBHj7BPnuEea4uTBBQ
decision · re:40f9dbdebb0dface1d4eb431a4da2648 · on:v1
adopted · N1 · as:I7

### release · dana@example.org · 2026-11-14T16:00:00Z · § · rev:5372cfdb · id:7d6b921ca72a91d65a2ffa720fb5aacc · sig:zDKisxkXilwp7K1Ba8JzjPpVd--dMUOaTdDFA8dcgaXOgIXdbHYP9Nu0eU20kDxtDbARERauU0iURjV01k8OCg
v2 · plan:31f752318a831b22353330a8b669cb56d1a9e6141747fdae83b944c50b73fb8e · owner:dana@example.org
incorporates: f464549885a98b5c18a4b6fa4e483e30
Adopted the online renewals rule as I7.
