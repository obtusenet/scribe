# Putting nginx in front of the editor over FastCGI

This is the recipe proved on OpenBSD with scribe 0.11.1 and nginx
1.30.5, and checked since by `make web-servers-check`.  It adds a
second editor instance on a Unix socket; the existing HTTP/Caddy
instance is untouched.  OpenBSD's httpd works the same way, with
`examples/web-servers/httpd.conf`.

## 1. One address, and it is a socket

`scribe.yaml` names the socket in `listen`; the shape of the value is
the protocol:

```yaml
listen: /var/www/run/scribe/fcgi.sock
content: /var/www/scribe-fcgi/content
out: /var/www/scribe-fcgi/site-out
```

The socket lives under `/var/www` on purpose.  OpenBSD's nginx package
chroots to `/var/www`, so a socket at `/var/run/scribe` is invisible to
it.  The same file is `/run/scribe/fcgi.sock` inside the chroot.

## 2. A service for the second instance

The package's rc script serves any number of instances: each is a link
to it, and reads the configuration named after it.  The socket's
directory is mode 2770 and group `www`: the socket is created 0660 with
the directory's group, so nginx can connect and nobody else can.

```sh
ln -s scribe /etc/rc.d/scribefcgi          # reads /etc/scribefcgi.yaml
install -d -o _scribe -g www -m 2770 /var/www/run/scribe
rcctl enable scribefcgi
rcctl start scribefcgi
```

The startup log says which protocol is being spoken:

```
scribe serve: /var/www/scribe-fcgi/content on
/var/www/run/scribe/fcgi.sock (FastCGI)
```

## 3. nginx

The htpasswd goes under the chroot:

```sh
mkdir -p /var/www/etc/nginx
openssl passwd -apr1 'the-password' > /tmp/hash
{ printf 'alice:'; cat /tmp/hash; } > /var/www/etc/nginx/scribe.htpasswd
chmod 644 /var/www/etc/nginx/scribe.htpasswd
```

Do not interpolate the hash into a double-quoted `sh -c` string: the
`$` in the `$apr1$...` hash is expanded, the file is silently garbage,
and nginx answers 403 to every request.

`/etc/nginx/scribe.conf` (the sample is `examples/web-servers/nginx.conf`)
needs the three parameters that matter.  Over FastCGI scribe takes the
user's name from `REMOTE_USER` and nothing else, and nginx's stock
`fastcgi_params` does not send it:

```nginx
location / {
	include fastcgi_params;
	fastcgi_param SCRIPT_NAME "";
	fastcgi_param PATH_INFO $uri;
	fastcgi_param REMOTE_USER $remote_user;
	fastcgi_param HTTP_X_FORWARDED_PROTO $scheme;
	fastcgi_pass unix:/run/scribe/fcgi.sock;
}
```

Include it from the `http` block of `/etc/nginx/nginx.conf`:

```nginx
http {
    include /etc/nginx/scribe.conf;
    ...
}
```

If port 80 keeps the package's default server, give the editor another
port and the published site another: the example uses 8281 and 8280.

## 4. Check the contract

```sh
curl -u alice:the-password -o /dev/null -w '%{http_code}\n' http://host:8281/
curl -s -o /dev/null -w '%{http_code}\n' http://host:8281/            # 401
curl -s -u alice:the-password http://host:8281/api/pages
```

Then create, save and publish a page through nginx.  The commit author
proves the user's name arrived:

```sh
git -C /var/www/scribe-fcgi/content log -1 --format='%an <%ae> %s'
```

It should name the basic-auth user, not a placeholder.

## Pitfalls found on the box

| symptom | cause |
|---|---|
| `bind: invalid argument` in tests | Unix socket path longer than `sockaddr_un.sun_path` (104 bytes on OpenBSD); the port's `TMPDIR` is long |
| 403 to every request, even with the right password | nginx chrooted to `/var/www` and cannot see `/etc/nginx/scribe.htpasswd` |
| 502 after fixing the password | nginx chrooted and cannot see `/var/run/scribe/fcgi.sock` |
| auth never succeeds, hash looks short | the `$apr1$...` hash was expanded by a shell |
| API 404 while `/` works | `SCRIPT_NAME`/`PATH_INFO` wrong; the app's routes are absolute |
| 401 with the right password | `REMOTE_USER` not sent: nginx's `fastcgi_params` leaves it out, and an `X-Forwarded-User` is dropped over FastCGI |

<!-- Copyright (c) 2026 Obtuse Networking LLC
     SPDX-License-Identifier: MIT -->
