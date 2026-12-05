"""Typed social tools: community size, activity and what people say, read
from sources that answer an automated reader.

- telegram_channel: t.me/s/<name> (the public web preview: subscriber
  count, the latest posts with views and dates) and t.me/<name> (the exact
  count; for a public group, members and online). No key.
- discord_invite: discord.com/api/v10/invites/<code>?with_counts=true,
  member and online counts. No key.
- reddit_search, reddit_community: the Reddit Data API through OAuth
  (application-only, client_credentials) when reddit_client_id and
  reddit_client_secret are in the keys folder. Logged-out Reddit JSON answers a
  login wall, so without them the tools say so.
- youtube_search: YouTube Data API v3 when a key is mounted (optional).
- x_search: X has no free read API; this runs a grounded web search limited
  to x.com and says plainly that the result is indirect.
- community_stats: CoinGecko's watchlist count, sentiment votes and the
  project's linked venues, then the Telegram and Discord counts of those
  venues in the same call. CoinGecko removed community_data (follower
  counts) on 28 Aug 2026.

Parsers are pure functions on the body; handlers return the same compact
JSON as the market tools (facts with sources, a few rows, notes). Author
names are never returned: counts and shares only."""
from __future__ import annotations

import base64
import html as _html
import re
import statistics
import time
from typing import Any
from urllib.parse import quote, urlencode, urlparse

from . import DataUnavailable, Got, USAGE, _wait_turn, fact, get_json, get_text, iso_from_unix, key, result
from ..tools import ToolContext, ToolFailed, ToolSpec

TG = "https://t.me"
DISCORD = "https://discord.com/api/v10"
REDDIT_TOKEN_URL = "https://www.reddit.com/api/v1/access_token"
REDDIT = "https://oauth.reddit.com"
YT = "https://www.googleapis.com/youtube/v3"

SOCIAL_TTL = 1800

REDDIT_HINT = ("Reddit needs OAuth app credentials (a 'script' app; add reddit_client_id and reddit_client_secret to "
               "the keys folder); not configured. Logged-out Reddit JSON returns a login wall, "
               "so Reddit cannot be read without them")
YOUTUBE_HINT = "YouTube needs a free YouTube Data API v3 key (optional; add it to the keys folder as youtube_api_key); not configured"
X_NOTE = ("X needs a paid API plan (pay per use; no free read access); not configured. Results below come from a "
          "grounded web search limited to x.com: INDIRECT (Google's index of X, the posts were not opened)")

# Subreddits whose posts count as promotion rather than discussion.
PROMO_SUBS = {"cryptomoonshots", "satoshistreetbets", "cryptomarsshots", "altstreetbets", "cryptocurrencytrading",
              "airdrops", "cryptoairdrops", "shitcoinmoonshots"}
# Neutral venues: a subject discussed here reaches beyond its own community.
NEUTRAL_SUBS = {"cryptocurrency", "defi", "ethfinance", "ethereum", "solana", "bitcoin", "cryptomarkets", "ethtrader",
                "binance", "sui", "base"}


def _arg(args: dict[str, Any], name: str) -> str:
    return str(args.get(name) or "").strip()


def median(xs: list[float]) -> float | None:
    xs = [x for x in xs if x is not None]
    return statistics.median(xs) if xs else None


def parse_count(text: str | None) -> int | None:
    """'5.01K', '9.36M', '5 005', '1,234' -> an integer (abbreviated forms
    are approximate)."""
    if not text:
        return None
    t = text.strip().replace(" ", " ").replace(",", "").replace(" ", "")
    m = re.fullmatch(r"([0-9]*\.?[0-9]+)([KMB]?)", t, re.I)
    if not m:
        return None
    mult = {"": 1, "K": 1_000, "M": 1_000_000, "B": 1_000_000_000}[m.group(2).upper()]
    return int(round(float(m.group(1)) * mult))


def _clean(fragment: str) -> str:
    fragment = re.sub(r"<br\s*/?>", " ", fragment)
    fragment = re.sub(r"<[^>]+>", "", fragment)
    return re.sub(r"\s+", " ", _html.unescape(fragment)).strip()


def _since_days(iso: str | None) -> float | None:
    if not iso:
        return None
    try:
        t = time.mktime(time.strptime(iso[:19], "%Y-%m-%dT%H:%M:%S")) - time.timezone
    except ValueError:
        return None
    return (time.time() - t) / 86400


# --- Telegram -------------------------------------------------------------

def tg_handle(raw: str) -> str:
    h = raw.strip()
    if h.startswith("@"):
        h = h[1:]
    if "t.me/" in h or "telegram.me/" in h:
        path = urlparse(h if "://" in h else "https://" + h).path.strip("/")
        parts = [p for p in path.split("/") if p]
        if parts and parts[0] == "s":
            parts = parts[1:]
        if not parts:
            raise DataUnavailable("give a Telegram channel name or a t.me link")
        h = parts[0]
    if h.startswith("+") or h.lower() == "joinchat":
        raise DataUnavailable("that is a private Telegram invite link; private chats have no public preview")
    if not re.fullmatch(r"[A-Za-z0-9_]{4,32}", h):
        raise DataUnavailable(f"{raw!r} is not a public Telegram name (4 to 32 letters, digits or underscores)")
    return h


def parse_tg_preview(text: str) -> dict[str, Any]:
    """The t.me/s/<name> page: title, description, counters and posts."""
    out: dict[str, Any] = {}
    m = re.search(r'class="tgme_channel_info_header_title"[^>]*>(.*?)</div>', text, re.S)
    out["title"] = _clean(m.group(1)) if m else None
    m = re.search(r'class="tgme_channel_info_description"[^>]*>(.*?)</div>', text, re.S)
    out["description"] = _clean(m.group(1))[:200] if m else None
    counters = {}
    for value, kind in re.findall(r'class="counter_value">([^<]+)</span>\s*<span class="counter_type">([^<]+)</span>', text):
        counters[kind.strip()] = parse_count(value)
    out["counters"] = counters
    posts = []
    for block in re.split(r'<div class="tgme_widget_message_wrap', text)[1:]:
        post = re.search(r'data-post="([^"]+)"', block)
        when = re.search(r'<time[^>]*datetime="([^"]+)"', block)
        views = re.search(r'class="tgme_widget_message_views">([^<]+)<', block)
        body = re.search(r'class="tgme_widget_message_text[^"]*"[^>]*>(.*?)</div>', block, re.S)
        posts.append({"post": post.group(1) if post else None, "date": when.group(1)[:19] + "Z" if when else None,
                      "views": parse_count(views.group(1)) if views else None,
                      "text": _clean(body.group(1))[:160] if body else ""})
    out["posts"] = [p for p in posts if p["post"]]
    return out


def parse_tg_page(text: str) -> dict[str, Any]:
    """The t.me/<name> page: the exact count line, for channels and groups."""
    m = re.search(r'class="tgme_page_extra">([^<]+)<', text)
    line = _clean(m.group(1)) if m else ""
    out: dict[str, Any] = {"line": line}
    for n, kind in re.findall(r"([0-9][0-9  ,]*)\s+(subscribers|members|online)", line.replace(" ", " ")):
        out[kind] = parse_count(n)
    m = re.search(r'class="tgme_page_title"[^>]*>(.*?)</div>', text, re.S)
    out["title"] = _clean(m.group(1)) if m else None
    return out


async def _telegram(ctx: ToolContext, handle: str) -> tuple[list[dict[str, Any]], list[dict[str, Any]], list[str]]:
    hdr = {"Accept": "text/html"}
    page = await get_text(ctx, f"{TG}/{handle}", source="Telegram", ttl=SOCIAL_TTL, headers=hdr,
                          errors={404: f"Telegram has no public channel or group named {handle}"})
    info = parse_tg_page(page.text)
    if not info.get("subscribers") and not info.get("members"):
        raise DataUnavailable(f"t.me/{handle} shows no subscriber or member count: it is a user, a bot, private, or does not exist")
    facts = []
    notes = []
    if info.get("subscribers") is not None:
        facts.append(fact("telegram_subscribers", info["subscribers"], "subscribers", None, page, f"t.me/{handle}: {info.get('title')}"))
    if info.get("members") is not None:
        facts.append(fact("telegram_members", info["members"], "members", None, page, f"public group {info.get('title')}"))
        if info.get("online") is not None:
            facts.append(fact("telegram_online", info["online"], "members online now", None, page))
            if info["members"]:
                facts.append(fact("telegram_online_share", 100 * info["online"] / info["members"], "percent", None, page, "computed"))
    prev = await get_text(ctx, f"{TG}/s/{handle}", source="Telegram", ttl=SOCIAL_TTL, headers=hdr)
    rows: list[dict[str, Any]] = []
    if 300 <= prev.status < 400 or "tgme_widget_message_wrap" not in prev.text:
        notes.append(f"t.me/s/{handle} has no public post preview (a group, or the preview is turned off): "
                     "post cadence and views are not readable")
        return facts, rows, notes
    p = parse_tg_preview(prev.text)
    posts = [x for x in p["posts"] if x["date"]]
    if not posts:
        notes.append("the preview lists no posts")
        return facts, rows, notes
    dates = sorted(x["date"] for x in posts)
    ages = [_since_days(d) for d in dates]
    views = [x["views"] for x in posts if x["views"] is not None]
    facts += [fact("telegram_posts_in_preview", len(posts), "posts", None, prev, "the preview shows the latest posts only"),
              fact("telegram_newest_post", dates[-1], "date", None, prev),
              fact("telegram_oldest_post_in_preview", dates[0], "date", None, prev),
              fact("telegram_posts_last_7d", sum(1 for a in ages if a is not None and a <= 7), "posts", None, prev),
              fact("telegram_posts_last_30d", sum(1 for a in ages if a is not None and a <= 30), "posts", None, prev,
                   "a lower bound when the preview's oldest post is under 30 days old")]
    if views:
        facts.append(fact("telegram_median_views", median(views), "views per post", None, prev))
        subs = info.get("subscribers")
        if subs:
            facts.append(fact("telegram_views_to_subscribers", 100 * median(views) / subs, "percent", None, prev,
                              "computed: median views / subscribers; low values suggest an inactive or bought audience"))
    for x in sorted(posts, key=lambda x: x["date"], reverse=True)[:5]:
        rows.append({"date": x["date"], "views": x["views"], "text": x["text"], "source_url": f"{TG}/{x['post']}",
                     "retrieved_at": prev.fetched_at})
    return facts, rows, notes


async def telegram_channel(ctx: ToolContext, args: dict[str, Any]) -> str:
    handle = tg_handle(_arg(args, "handle") or _arg(args, "channel"))
    facts, rows, notes = await _telegram(ctx, handle)
    return result("telegram_channel", f"t.me/{handle}", facts, rows, notes + ["rows: the latest posts with views (text cut)"])


# --- Discord --------------------------------------------------------------

def discord_code(raw: str) -> str:
    c = raw.strip()
    if "/" in c:
        path = urlparse(c if "://" in c else "https://" + c).path.strip("/")
        c = path.split("/")[-1]
    if not re.fullmatch(r"[A-Za-z0-9-]{2,40}", c):
        raise DataUnavailable(f"{raw!r} is not a Discord invite code or link")
    return c


def parse_discord_invite(d: dict[str, Any], got: Got) -> list[dict[str, Any]]:
    g = d.get("guild") or {}
    members, online = d.get("approximate_member_count"), d.get("approximate_presence_count")
    out = [fact("discord_members", members, "members", None, got, f"server {g.get('name')}"),
           fact("discord_online", online, "members online now", None, got)]
    if members and online is not None:
        out.append(fact("discord_online_share", 100 * online / members, "percent", None, got,
                        "computed: online / members; under about 3 percent suggests a dormant or inflated server"))
    feats = set(g.get("features") or [])
    flags = [f for f in ("VERIFIED", "PARTNERED", "COMMUNITY", "DISCOVERABLE") if f in feats]
    out.append(fact("discord_server_flags", ", ".join(flags) or "none", "list", None, got, "VERIFIED and PARTNERED are granted by Discord"))
    if d.get("expires_at"):
        out.append(fact("discord_invite_expires", d["expires_at"], "date", None, got))
    return out


async def _discord(ctx: ToolContext, code: str) -> tuple[list[dict[str, Any]], str]:
    got = await get_json(ctx, f"{DISCORD}/invites/{quote(code)}?with_counts=true&with_expiration=true", source="Discord",
                         ttl=SOCIAL_TTL, errors={404: f"Discord invite {code} is invalid or expired"})
    name = ((got.data or {}).get("guild") or {}).get("name") or code
    return parse_discord_invite(got.data or {}, got), name


async def discord_invite(ctx: ToolContext, args: dict[str, Any]) -> str:
    code = discord_code(_arg(args, "code") or _arg(args, "invite"))
    facts, name = await _discord(ctx, code)
    return result("discord_invite", f"discord {name} ({code})", facts)


# --- Reddit (OAuth) -----------------------------------------------------------

_reddit_token: dict[str, Any] = {}


def reddit_configured() -> bool:
    return bool(key("REDDIT_CLIENT_ID") and key("REDDIT_CLIENT_SECRET"))


async def _reddit_bearer() -> str:
    """An application-only token (client_credentials), kept until a minute
    before it expires. Neither the secret nor the token is ever stored,
    snapshotted or shown."""
    import json

    from .. import data as _data
    now = time.time()
    if _reddit_token.get("value") and _reddit_token.get("until", 0) > now:
        return _reddit_token["value"]
    cid, secret = key("REDDIT_CLIENT_ID"), key("REDDIT_CLIENT_SECRET")
    if not (cid and secret):
        raise DataUnavailable(REDDIT_HINT)
    basic = base64.b64encode(f"{cid}:{secret}".encode()).decode()
    await _wait_turn("www.reddit.com")
    try:
        status, _, raw = await _data.TRANSPORT("POST", REDDIT_TOKEN_URL, {"authorization": f"Basic {basic}",
                                                                          "content-type": "application/x-www-form-urlencoded"},
                                               b"grant_type=client_credentials")
    except ToolFailed:
        raise
    except Exception as exc:
        raise DataUnavailable(f"Reddit token endpoint did not answer ({type(exc).__name__}); Reddit is unavailable for now")
    if status in (401, 403):
        raise DataUnavailable(f"Reddit refused the app credentials (HTTP {status}); check reddit_client_id and "
                              "reddit_client_secret, and that the app is approved for Data API access")
    if status >= 400:
        raise DataUnavailable(f"Reddit token endpoint answered HTTP {status}; Reddit is unavailable for now")
    try:
        d = json.loads(raw)
        token = d["access_token"]
        ttl = float(d.get("expires_in") or 3600)
    except (ValueError, KeyError, TypeError):
        raise DataUnavailable("Reddit token endpoint answered without a token; Reddit is unavailable for now")
    _reddit_token.update(value=token, until=now + max(ttl - 60, 60))
    return token


async def _reddit_get(ctx: ToolContext, path: str, params: dict[str, Any], errors: dict[int, str] | None = None) -> Got:
    url = f"{REDDIT}{path}?{urlencode({**params, 'raw_json': 1})}"
    if not reddit_configured() and not ctx.replay:
        raise DataUnavailable(REDDIT_HINT)
    token = "" if ctx.replay else await _reddit_bearer()
    return await get_json(ctx, url, source="Reddit", ttl=SOCIAL_TTL, headers={"authorization": f"bearer {token}"},
                          errors={401: "Reddit refused the token (HTTP 401); Reddit is unavailable for now",
                                  403: "Reddit: this subreddit is private, quarantined or banned",
                                  **(errors or {})})


def reddit_posts(d: dict[str, Any]) -> list[dict[str, Any]]:
    out = []
    for c in ((d or {}).get("data") or {}).get("children") or []:
        p = c.get("data") or {}
        if c.get("kind") != "t3":
            continue
        out.append(p)
    return out


def reddit_post_facts(posts: list[dict[str, Any]], got: Got, label: str, limit: int, home: str | None = None) -> tuple[list[dict[str, Any]], list[dict[str, Any]]]:
    n = len(posts)
    facts = [fact(f"{label}_posts_found", f"{n}+" if n >= limit else n, "posts", None, got)]
    if not posts:
        return facts, []
    ages = [(time.time() - float(p.get("created_utc") or 0)) / 86400 for p in posts]
    authors = [p.get("author") for p in posts if p.get("author") and p.get("author") != "[deleted]"]
    counts: dict[str, int] = {}
    for a in authors:
        counts[a] = counts.get(a, 0) + 1
    top3 = sum(sorted(counts.values(), reverse=True)[:3])
    subs: dict[str, int] = {}
    for p in posts:
        s = (p.get("subreddit") or "").lower()
        subs[s] = subs.get(s, 0) + 1
    dates = sorted(iso_from_unix(p.get("created_utc")) for p in posts if p.get("created_utc"))
    facts += [fact(f"{label}_posts_last_7d", sum(1 for a in ages if a <= 7), "posts", None, got),
              fact(f"{label}_posts_last_30d", sum(1 for a in ages if a <= 30), "posts", None, got),
              fact(f"{label}_newest_post", dates[-1] if dates else None, "date", None, got),
              fact(f"{label}_oldest_post", dates[0] if dates else None, "date", None, got),
              fact(f"{label}_unique_authors", len(counts), "authors", None, got),
              fact(f"{label}_top3_author_share", 100 * top3 / len(authors) if authors else None, "percent", None, got,
                   "share of posts by the three most frequent authors; high means a few voices"),
              fact(f"{label}_median_score", median([p.get("score") for p in posts]), "points", None, got),
              fact(f"{label}_median_comments", median([p.get("num_comments") for p in posts]), "comments", None, got),
              fact(f"{label}_median_upvote_ratio", median([p.get("upvote_ratio") for p in posts]), "ratio", None, got),
              fact(f"{label}_subreddits", ", ".join(f"r/{s} {c}" for s, c in sorted(subs.items(), key=lambda x: -x[1])[:6]), "list", None, got)]
    promo = sum(c for s, c in subs.items() if s in PROMO_SUBS)
    neutral = sum(c for s, c in subs.items() if s in NEUTRAL_SUBS)
    facts += [fact(f"{label}_promo_sub_share", 100 * promo / n, "percent", None, got, "posts in moonshot, airdrop and shill subreddits"),
              fact(f"{label}_neutral_sub_share", 100 * neutral / n, "percent", None, got,
                   "posts in large neutral venues (r/CryptoCurrency, r/defi, r/solana and similar)")]
    if home:
        facts.append(fact(f"{label}_own_sub_share", 100 * subs.get(home.lower(), 0) / n, "percent", None, got))
    stickied = sum(1 for p in posts if p.get("stickied") or p.get("distinguished") == "moderator")
    if stickied:
        facts.append(fact(f"{label}_moderator_posts", stickied, "posts", None, got, "stickied or moderator posts"))
    rows = []
    for p in sorted(posts, key=lambda p: -(p.get("score") or 0))[:6]:
        rows.append({"date": iso_from_unix(p.get("created_utc")), "subreddit": p.get("subreddit"), "title": (p.get("title") or "")[:140],
                     "score": p.get("score"), "comments": p.get("num_comments"), "upvote_ratio": p.get("upvote_ratio"),
                     "flair": p.get("link_flair_text"), "source_url": "https://www.reddit.com" + (p.get("permalink") or ""),
                     "retrieved_at": got.fetched_at})
    return facts, rows


PERIODS = {"day", "week", "month", "year", "all"}


async def reddit_search(ctx: ToolContext, args: dict[str, Any]) -> str:
    query, sub = _arg(args, "query"), _arg(args, "subreddit").removeprefix("r/").removeprefix("/r/").strip("/")
    period = _arg(args, "period").lower() or "month"
    if period not in PERIODS:
        period = "month"
    sort = _arg(args, "sort").lower() or "new"
    if sort not in ("new", "top", "relevance", "comments"):
        sort = "new"
    if not query and not sub:
        raise DataUnavailable("give a query, a subreddit, or both")
    if sub and not re.fullmatch(r"[A-Za-z0-9_]{2,21}", sub):
        raise DataUnavailable(f"{sub!r} is not a subreddit name")
    limit = 25
    if sub and query:
        got = await _reddit_get(ctx, f"/r/{sub}/search", {"q": query, "restrict_sr": 1, "sort": sort, "t": period, "limit": limit,
                                                           "type": "link"}, {404: f"r/{sub} does not exist"})
    elif sub:
        got = await _reddit_get(ctx, f"/r/{sub}/{'top' if sort == 'top' else 'new'}", {"t": period, "limit": limit},
                                {404: f"r/{sub} does not exist"})
    else:
        got = await _reddit_get(ctx, "/search", {"q": query, "sort": sort, "t": period, "limit": limit, "type": "link"})
    facts, rows = reddit_post_facts(reddit_posts(got.data), got, "reddit", limit, sub or None)
    subject = (f"r/{sub} " if sub else "") + (f"'{query}'" if query else "") + f" ({period}, {sort})"
    return result("reddit_search", subject.strip(), facts, rows,
                  ["rows: the highest scoring posts; author names are not returned", "reliability: social"])


def subreddit_facts(d: dict[str, Any], got: Got) -> list[dict[str, Any]]:
    a = (d or {}).get("data") or {}
    return [fact("subreddit_subscribers", a.get("subscribers"), "subscribers", None, got, f"r/{a.get('display_name')}"),
            fact("subreddit_active_users", a.get("active_user_count") or a.get("accounts_active"), "users online now", None, got),
            fact("subreddit_created", iso_from_unix(a.get("created_utc")), "date", None, got),
            fact("subreddit_type", a.get("subreddit_type"), "label", None, got),
            fact("subreddit_nsfw", a.get("over18"), "flag", None, got)]


async def reddit_community(ctx: ToolContext, args: dict[str, Any]) -> str:
    sub = _arg(args, "subreddit").removeprefix("r/").removeprefix("/r/").strip("/")
    if "reddit.com/r/" in sub:
        sub = sub.split("reddit.com/r/", 1)[1].split("/")[0]
    if not re.fullmatch(r"[A-Za-z0-9_]{2,21}", sub):
        raise DataUnavailable(f"{sub!r} is not a subreddit name")
    about = await _reddit_get(ctx, f"/r/{sub}/about", {}, {404: f"r/{sub} does not exist"})
    facts = subreddit_facts(about.data, about)
    new = await _reddit_get(ctx, f"/r/{sub}/new", {"limit": 25})
    f2, rows = reddit_post_facts(reddit_posts(new.data), new, "recent", 25, sub)
    return result("reddit_community", f"r/{sub}", facts + f2, rows, ["recent_*: the 25 newest posts", "reliability: social"])


# --- YouTube (optional key) ---------------------------------------------------

# search.list has its own daily bucket of 100 calls (developers.google.com/youtube/v3/determine_quota_cost);
# the tool stops a little short of it.
YOUTUBE_SEARCHES_PER_DAY = 90


async def youtube_search(ctx: ToolContext, args: dict[str, Any]) -> str:
    query = _arg(args, "query")
    if not query:
        raise DataUnavailable("query is required")
    k = key("YOUTUBE_API_KEY")
    if not k:
        raise DataUnavailable(YOUTUBE_HINT)
    used = (USAGE.day().get("www.googleapis.com") or {}).get("calls", 0)
    if used >= 2 * YOUTUBE_SEARCHES_PER_DAY:
        raise DataUnavailable("YouTube: today's search allowance is used up; held back until tomorrow (Pacific time)")
    try:
        days = max(1, min(365, int(args.get("days") or 90)))
    except (TypeError, ValueError):
        days = 90
    after = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(time.time() - days * 86400))
    s = await get_json(ctx, f"{YT}/search?{urlencode({'part': 'snippet', 'type': 'video', 'order': 'relevance', 'maxResults': 10, 'publishedAfter': after, 'q': query, 'key': k})}",
                       source="YouTube", ttl=SOCIAL_TTL, errors={403: "YouTube refused the key or the daily quota is used up"})
    items = [i for i in (s.data or {}).get("items") or [] if (i.get("id") or {}).get("videoId")]
    facts = [fact("youtube_videos_found", f"{len(items)}+" if len(items) >= 10 else len(items), "videos", None, s, f"last {days} days")]
    if not items:
        return result("youtube_search", query, facts)
    ids = ",".join(i["id"]["videoId"] for i in items)
    v = await get_json(ctx, f"{YT}/videos?{urlencode({'part': 'statistics,snippet', 'id': ids, 'key': k})}", source="YouTube", ttl=SOCIAL_TTL)
    stats = {x.get("id"): x for x in (v.data or {}).get("items") or []}
    views = [int((stats.get(i["id"]["videoId"], {}).get("statistics") or {}).get("viewCount") or 0) for i in items]
    channels = {i["snippet"].get("channelId") for i in items}
    facts += [fact("youtube_channels", len(channels), "channels", None, s),
              fact("youtube_median_views", median(views), "views", None, v),
              fact("youtube_total_views", sum(views), "views", None, v)]
    rows = []
    for i, n in sorted(zip(items, views), key=lambda x: -x[1])[:6]:
        sn = i["snippet"]
        rows.append({"date": sn.get("publishedAt"), "channel": sn.get("channelTitle"), "title": (sn.get("title") or "")[:120],
                     "views": n, "source_url": f"https://www.youtube.com/watch?v={i['id']['videoId']}", "retrieved_at": v.fetched_at})
    return result("youtube_search", query, facts, rows, ["YouTube statistics may be kept 30 days at most (YouTube API terms)"])


# --- X (no free read path) ------------------------------------------------------

async def x_search(ctx: ToolContext, args: dict[str, Any]) -> str:
    query = _arg(args, "query") or _arg(args, "handle")
    if not query:
        raise DataUnavailable("query is required")
    from ..tools import ToolDenied, search
    q = query if "site:x.com" in query else f"{query} site:x.com"
    try:
        out = await search(ctx, {"query": f"Posts on X (Twitter) about: {q}. Quote what the posts say, with dates and accounts."})
    except (ToolDenied, ToolFailed) as exc:
        raise DataUnavailable(f"X needs a paid API plan (no free read access); not configured, and the indirect route "
                              f"(grounded search) failed too: {exc}")
    return f"[{X_NOTE}; cite with reliability social]\n{out}"


# --- CoinGecko links and the venues they name ----------------------------------

def coin_links(d: dict[str, Any]) -> dict[str, Any]:
    links = (d or {}).get("links") or {}
    chats = [u for u in (links.get("chat_url") or []) if u]
    return {"twitter": links.get("twitter_screen_name") or None,
            "telegram": links.get("telegram_channel_identifier") or None,
            "subreddit": links.get("subreddit_url") or None,
            "discord": [u for u in chats if "discord.gg" in u or "discord.com/invite" in u],
            "other_chats": [u for u in chats if not ("discord.gg" in u or "discord.com/invite" in u)][:3],
            "announcements": [u for u in (links.get("announcement_url") or []) if u][:3],
            "homepage": [u for u in (links.get("homepage") or []) if u][:1]}


async def community_stats(ctx: ToolContext, args: dict[str, Any]) -> str:
    from . import sources as S
    from .tools import _cg_headers
    cid = _arg(args, "coingecko_id")
    if not cid:
        raise DataUnavailable("coingecko_id is required")
    g = await get_json(ctx, S.coin_url(cid), source="CoinGecko", headers=_cg_headers(), ttl=300,
                       errors={404: f"CoinGecko has no coin with id {cid!r}"})
    d = g.data or {}
    links = coin_links(d)
    facts = [fact("coingecko_watchlist_users", d.get("watchlist_portfolio_users"), "users", None, g,
                  "CoinGecko users with the coin on a watchlist or portfolio"),
             fact("coingecko_sentiment_up", d.get("sentiment_votes_up_percentage"), "percent", None, g, "CoinGecko visitor votes today"),
             fact("x_account", links["twitter"], "handle", None, g),
             fact("telegram_link", links["telegram"], "handle", None, g),
             fact("subreddit_link", links["subreddit"], "url", None, g),
             fact("discord_links", ", ".join(links["discord"]) or None, "list", None, g),
             fact("other_chat_links", ", ".join(links["other_chats"]) or None, "list", None, g)]
    notes = ["CoinGecko removed community_data (follower and subscriber counts) on 28 Aug 2026; counts below come from "
             "the venues themselves"]
    rows: list[dict[str, Any]] = []
    if links["telegram"]:
        try:
            f2, r2, n2 = await _telegram(ctx, tg_handle(links["telegram"]))
            facts += f2
            rows += r2[:3]
            notes += n2
        except ToolFailed as exc:
            notes.append(f"telegram {links['telegram']}: {exc}")
    for u in links["discord"][:1]:
        try:
            f3, _ = await _discord(ctx, discord_code(u))
            facts += f3
        except ToolFailed as exc:
            notes.append(f"discord {u}: {exc}")
    if links["subreddit"]:
        notes.append("subreddit: call reddit_community" if reddit_configured() else f"subreddit: {REDDIT_HINT}")
    if links["twitter"]:
        notes.append("X: no free read API; x_search gives indirect mentions")
    return result("community_stats", d.get("id") or cid, facts, rows, notes)


# --- Registry -------------------------------------------------------------------------

SPECS = [
    ToolSpec("community_stats", "A coin's community at a glance from its CoinGecko id: watchlist users, sentiment votes, the "
             "official X, Telegram, Discord and subreddit links, and in the same call the Telegram subscriber count and "
             "recent post cadence and the Discord member and online counts. Start here.",
             {"type": "object", "properties": {"coingecko_id": {"type": "string"}}, "required": ["coingecko_id"]}, community_stats),
    ToolSpec("telegram_channel", "A public Telegram channel or group by name or t.me link: exact subscriber (or member and "
             "online) count, and from the public preview the latest posts with dates and views, posts in the last 7 and 30 "
             "days, median views and views/subscribers. No key.",
             {"type": "object", "properties": {"handle": {"type": "string"}}, "required": ["handle"]}, telegram_channel),
    ToolSpec("discord_invite", "A Discord server from an invite code or discord.gg link: member count, members online, "
             "online share, and Discord's verified or partnered flags. No key.",
             {"type": "object", "properties": {"code": {"type": "string"}}, "required": ["code"]}, discord_invite),
    ToolSpec("reddit_search", "Reddit posts for a query, inside one subreddit or site wide, over a period (day, week, month, "
             "year, all; sort new or top): posts in 7 and 30 days, unique authors, top-3 author share, median score, comments "
             "and upvote ratio, which subreddits (promo versus neutral venues), and the top posts. Needs the Reddit app "
             "credentials; says so when not configured.",
             {"type": "object", "properties": {"query": {"type": "string"}, "subreddit": {"type": "string"},
                                               "period": {"type": "string"}, "sort": {"type": "string"}}}, reddit_search),
    ToolSpec("reddit_community", "A subreddit's health: subscribers, users online, age, and the cadence, authors and scores of "
             "its 25 newest posts. Needs the Reddit app credentials; says so when not configured.",
             {"type": "object", "properties": {"subreddit": {"type": "string"}}, "required": ["subreddit"]}, reddit_community),
    ToolSpec("youtube_search", "YouTube videos about a query in the last N days (default 90): count, channels, median and total "
             "views, the most viewed. Needs an optional YouTube key; says so when not configured.",
             {"type": "object", "properties": {"query": {"type": "string"}, "days": {"type": "integer"}}, "required": ["query"]},
             youtube_search),
    ToolSpec("x_search", "X (Twitter) mentions. X has no free read API, so this is a grounded web search limited to x.com: "
             "INDIRECT, the posts are not opened; cite with reliability social. Counts against the search limit.",
             {"type": "object", "properties": {"query": {"type": "string"}}, "required": ["query"]}, x_search),
]
