# 「[Opus 5.6] Holds process $1 at the role iOS calls NonUserInteractive for $2 seconds, set the way its runningboardd sets one.」
# 「[Opus 5.6] In the role it gives an app behind another, Background, the app was ready to run and got no processor for 25」
# 「[Opus 5.6] seconds and more, on 3 processors with 200 programs waiting: run 51990529208. Held at this one it is on time: 51993879163.」
import ctypes, sys, time

NON_USER_INTERACTIVE = 3
pid, seconds = int(sys.argv[1]), int(sys.argv[2])
libc = ctypes.CDLL(None, use_errno=True)
until = time.time() + seconds
while time.time() < until:
    if libc.setpriority(6, pid, NON_USER_INTERACTIVE):
        sys.exit(f"process {pid} was not given the role: errno {ctypes.get_errno()}")
    time.sleep(1)
