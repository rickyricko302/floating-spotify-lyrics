# Floating Spotify Lyrics

A macOS and Windows desktop utility that displays **Synced Lyrics** for the currently playing Spotify **Track**.

## Language

**Track**:
A song currently playing in Spotify, identified by its title, artist, album, and duration.
_Avoid_: Song, item, media

**Synced Lyrics**:
Line-by-line timestamped lyrics aligned to a **Track**'s playback position.
_Avoid_: LRC, timed lyrics, karaoke

**Plain Lyrics**:
Unsynchronized lyric text without timestamps; ignored by Floating Spotify Lyrics because it cannot follow playback progress.
_Avoid_: Unsynced lyrics, static lyrics

**Instrumental**:
A verified state indicating a **Track** contains no vocals and therefore has no **Synced Lyrics**, distinct from an unsuccessful lookup.
_Avoid_: Empty, no lyrics

**Manual Override**:
User-supplied **Synced Lyrics** stored locally that always take precedence over the **Lyrics Cache** and any **Lyrics Provider**.
_Avoid_: Local lyrics, user cache

**Lyrics Cache**:
Automatically persisted lookup results from a **Lyrics Provider**, kept separate from **Manual Override** files so repeated playback avoids redundant lookups.
_Avoid_: Local lyrics, offline store

**Lyrics Provider**:
An external service capable of returning **Synced Lyrics** or **Instrumental** status for a **Track**.
_Avoid_: API, fetcher, source

**Island**:
The compact floating overlay that displays the active **Track** and its **Synced Lyrics** above other windows.
_Avoid_: Window, widget, bar, popup

**Playback Controls**:
The collapsible set of transport actions (previous, play/pause, next) inside the **Island**, hidden by default to minimize screen footprint.
_Avoid_: Buttons, toolbar, footer
