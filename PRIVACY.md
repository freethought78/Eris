# Privacy: what the Eris app sends, and where

The Eris app sends what you do only to the servers you choose to join and to the people you
talk with on them. It has no accounts with Eris itself, no advertising and no analytics. This
page lists every place the app connects to, what goes there and how to turn it off.

## The servers you join

What you do on a server goes to that server, run by its owner. Your app locks these before they
leave your PC, with keys only members have, so the owner, the machine and its storage can't read
them: **messages** (in rooms and direct), polls and reactions, **files** and their names.

The server can see: your name, picture and profile, room names and topics, who's a member, who wrote
in which room and when (not what), how big files are, which calls you're in, games on its table, and
your internet address (every server you connect to sees it, and its own log keeps it for 3 days), and
the day you were last there (kept so its owner can choose to let go of members nobody has seen for a
long time; only the owner is shown it, a week before someone goes).
A server that hasn't been set up for locked messages yet (its owner hasn't opened Eris since the
update) also sees messages and files; so does it those written before.

- **Files** may be kept in outside storage chosen by the server's owner (for example
  Cloudflare R2), which holds only locked copies.
- **Diagnostics** (Settings, About Eris): to help a server's owner fix problems, the app
  sends them, and nobody else, what's about their server: its errors and, once you're in a call
  there, its own log during it, how your calls and shares connect and how well they arrive, your
  graphics card and its driver, what kind of router you have and whether a VPN is on. While
  Eris is being tested, when a share drops or the streaming helper fails, also a few minutes
  of your PC's own error log: graphics drivers, sound devices, and the names of programs that
  crashed. Never your messages, your internet address, your VPN's name or the other servers
  you're on. They're kept for 3 days; on the Eris project's own
  server, short figures of shares watched by several people (how long, how they were passed on, how
  well they arrived; member numbers, no names) are kept until they've been studied. You can turn
  this off there.
- How long a server keeps messages and chat files is set by its owner and shown in its
  settings. Files put in a room's **Files** tab stay until someone deletes them.
- **When you leave a server** (right-click its icon), your profile, pictures, roles and sign-ins there are
  deleted after 7 days. Your name stays on what you wrote, until the server's time for keeping messages is up.
  If its owner lets you go after a long absence, the files you sent in chat are deleted too. Its backups
  can hold them until those run out.

## The people you talk with

Voice, cameras, screen shares and Play Together go straight between your PC and theirs, so
each can learn the other's internet address (a rough location; it doesn't open your PC).
**Private mode** (Settings, Voice & video) stops your PC from making direct connections.

## Eris's introducer

When a server can't be reached directly (it's behind a home router), the app asks Eris's
introducer (`ft.erischat.net`, run by the Eris project) to introduce the two. The
introducer learns which server address you're trying to reach and your internet address.
It never carries your chat, voice or files, and the server's certificate is checked end to
end. A server that's reachable directly never needs it. When a server is on your own home
network, the app also asks the introducer for your PC's internet address, so that calls can
connect. If you host a server, it registers with the introducer, so friends can get in.

You can turn this off: on the Windows installer's privacy page, or any time in Settings,
Network. Eris then contacts no introducer at all.

## Updates

The app checks GitHub (`github.com`, where Eris is published) for new versions and downloads
them from there. GitHub sees your internet address and which version you have. Updates
are required to keep using servers, so this can't be turned off.

## Links in chat

To show a link's preview (its title, a few words and its picture), your own app reads that
page, as when you open it: the site sees your address. YouTube links are shown with
YouTube's own title and picture, and play from YouTube. Put a link in `<angle brackets>` for
no preview, or switch previews off in Settings, Appearance.

## Eris in a browser

The web client (app.erischat.net) is a page served by Cloudflare Pages, which sees that
your browser loaded it (your address, as for any website), never anything you do in Eris
afterwards: from then on the page talks only to the servers you join, as the app does.
Your memberships (each server's name and your sign-in token for it) are kept in that
browser's own storage; clearing the site's data removes them. Diagnostics, files and calls
work as described above.

## Your account and sign-in links

Your account's key stays on your devices (the app's folder, or the browser's storage).
When you make a sign-in link, your app encrypts the key and your server list with a secret
that only the link holds (after `#`, which browsers never send anywhere) and leaves the
encrypted copy for up to 10 minutes with the web client's mailbox on Cloudflare
(app.erischat.net), which can't read it and deletes it once it's opened.

## Hosting a server

If you run a server, it keeps what its members send it (as above) on your PC or in the
outside storage you pick, and it keeps in touch with the introducer unless you've turned that off.
You are the one responsible for that data.

## Others' privacy policies

Eris uses a few services run by others, as described above. Theirs:
[GitHub](https://docs.github.com/en/site-policy/privacy-policies/github-general-privacy-statement)
(updates, and FFmpeg's download),
[Cloudflare](https://www.cloudflare.com/privacypolicy/) (the website, the web client, sign-in
links, and files on servers whose owner chose its storage) and
[Google](https://policies.google.com/privacy) (YouTube links).

Questions: [open an issue on GitHub](https://github.com/freethought78/Eris/issues).
