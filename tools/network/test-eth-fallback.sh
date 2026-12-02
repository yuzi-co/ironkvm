#!/bin/sh
# S30eth goes on to DHCP and the reserve address when no static address was
# taken, also on an interface that already has an IPv6 address.
#
#   test-eth-fallback.sh [path-to-S30eth]
#
# The flush at the top of start is `ip -4`, so the IPv6 link-local stays. A
# check for "inet" also matches "inet6", and a board whose static address is
# already in use on the network then kept only that link-local: no DHCP, no
# reserve address, no IPv4 at all.
S30=${1:-$(dirname "$0")/../../kvmapp/system/init.d/S30eth}
[ -f "$S30" ] || { echo "no S30eth at $S30"; exit 2; }

WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT

fails=0
t() { if [ "$2" = 0 ]; then echo "ok   - $1"; else echo "FAIL - $1"; fails=1; fi; }

mkdir -p "$WORK/path" "$WORK/boot" "$WORK/etc"
printf '10.9.8.7/24 10.9.8.1\n' > "$WORK/boot/eth.nodhcp"
sed -e "s|/boot/|$WORK/boot/|g" -e "s|/etc/|$WORK/etc/|g" "$S30" > "$WORK/S30eth"

# `ip a show` answers what $WORK/addrs holds. udhcpc adds $LEASE to it, so an
# empty LEASE is a network with no DHCP server.
cat > "$WORK/path/ip" <<'STUB'
#!/bin/sh
echo "ip $*" >> "$WORK/trace"
case " $* " in *" show "*)
    case " $* " in
        *" -4 "*) grep 'inet ' "$WORK/addrs" ;;
        *)        cat "$WORK/addrs" ;;
    esac
    ;;
esac
exit 0
STUB
cat > "$WORK/path/arping" <<'STUB'
#!/bin/sh
exit "$ARPING"
STUB
cat > "$WORK/path/udhcpc" <<'STUB'
#!/bin/sh
echo "udhcpc $*" >> "$WORK/trace"
[ -z "$LEASE" ] || echo "    inet $LEASE scope global eth0" >> "$WORK/addrs"
STUB
chmod 755 "$WORK"/path/*

# run <arping status> <lease>
run() {
    : > "$WORK/trace"
    cat > "$WORK/addrs" <<'ADDRS'
2: eth0: <BROADCAST,MULTICAST,UP,LOWER_UP> mtu 1500
    link/ether 48:da:35:00:00:01 brd ff:ff:ff:ff:ff:ff
    inet6 fe80::4ada:35ff:fe00:1/64 scope link
ADDRS
    ( PATH="$WORK/path:$PATH" WORK=$WORK ARPING=$1 LEASE=$2 DEVINFO=/nonexistent
      export PATH WORK ARPING LEASE DEVINFO
      $SH "$WORK/S30eth" start ) > /dev/null 2>&1
}

# The script writes `&>`, which busybox ash and bash read as a redirection.
# dash reads it as a background job, so a run under dash would not be the
# script the board runs.
SH=
for s in "busybox sh" "bash"; do
    command -v "${s%% *}" > /dev/null 2>&1 && { SH=$s; break; }
done
[ -n "$SH" ] || { echo "needs busybox or bash"; exit 2; }

run 1 ""
grep -q '^udhcpc -i eth0 ' "$WORK/trace"
t "a conflicting static address falls back to DHCP with an IPv6 link-local up" $?
grep -q '^ip a add 192\.168\.90\.1/22 brd . dev eth0$' "$WORK/trace"
t "and to the reserve address when DHCP gives none" $?

run 1 10.9.8.55/24
! grep -q 'add 192\.168\.90\.1' "$WORK/trace"
t "a lease keeps the reserve address away" $?

exit $fails
