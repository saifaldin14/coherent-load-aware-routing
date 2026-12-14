------------------------ MODULE LookAsideDynamic ------------------------
(***************************************************************************)
(* CoLA's plan changes and failures, for one key with a home server Home   *)
(* and one other server Rep that may become a replica.                     *)
(*                                                                         *)
(* The controller moves Rep through out -> joining -> in -> retiring ->    *)
(* out.  A joining replica is in the write set only; it may become        *)
(* readable after Grace.  A retiring replica stays in the write set for   *)
(* TTL + Grace + Lease, so copies left on it, including copies filled by   *)
(* reads routed to it before it retired, expire before writers stop       *)
(* maintaining it.  A role change starts a new epoch; the controller also *)
(* resends its current plan once per time unit.  Plans reach proxies      *)
(* within MaxDelay (or are lost) and may arrive out of order; a proxy     *)
(* installs only a newer plan (higher epoch, or the same epoch sent       *)
(* later) and trusts it for PlanGrace after installing it.  An untrusted  *)
(* or missing plan (after a proxy restart) means: read the home, write    *)
(* every server.  A restarted controller has forgotten Rep's role: for    *)
(* Grace its plans tell writers to maintain every server ("all"), and Rep *)
(* may not become readable before TTL + Grace + Lease.                    *)
(*                                                                         *)
(* A lease placeholder lives for Lease, so a fill lands at most Lease      *)
(* after its read took the lease; a read takes its lease in the time unit *)
(* it was routed (the proxy's cache timeout is far below a time unit).    *)
(*                                                                         *)
(* Time is modelled by ages and countdowns that a Tick advances, so runs  *)
(* are unbounded in time; reads, writes, role changes and failures are    *)
(* bounded.  Copies on Rep live for TTL (fills and in-place updates set   *)
(* it); the home copy does not expire.  Items can be evicted at any time. *)
(* A cache operation of a write may fail; the write is then reported as   *)
(* failed, never acknowledged.  Reads use the lease protocol of           *)
(* LookAside.tla; a write's delete or version-guarded update of one       *)
(* server is one step here (LookAside.tla checks the interleavings inside *)
(* an update).                                                             *)
(*                                                                         *)
(* FreshRead: a read returns no version older than one acknowledged       *)
(* before the read started.  Bug selects a variant that must violate it:  *)
(*   "noGrace"       a joining replica becomes readable at once            *)
(*   "earlyRetire"   a retiring replica leaves the write set at once       *)
(*   "acceptOld"     proxies install older plans                           *)
(*   "slowPlans"     plans may arrive later than MaxDelay                  *)
(*   "restartTrust"  a proxy without a plan writes only to the home        *)
(*   "noQuiet"       a restarted controller skips the quiet period         *)
(*   "ackAfterFail"  a write is acknowledged after a failed operation      *)
(*   "updNoTTL"      an in-place update makes a replica copy permanent     *)
(*   "tightGrace"    Grace = PlanGrace + MaxDelay (no margin)              *)
(*   "lateLease"     a read may take its lease any time after it was      *)
(*                   routed, and a replica's placeholder lives for TTL     *)
(***************************************************************************)
EXTENDS Naturals, FiniteSets, TLC

CONSTANTS Proxies, Readers, Writers, Mode, Bug,
          Grace, PlanGrace, MaxDelay, TTL, Lease, MaxReads, MaxWrites, MaxChanges,
          Failures, ProxyRestarts, CtlRestarts

Home == "home"
Rep == "rep"
Servers == {Home, Rep}
Forever == TTL + 1                       \* remaining life of a copy that never expires
Cap(x, c) == IF x > c THEN c ELSE x
AgeCap == PlanGrace + MaxDelay + 2        \* ages beyond this behave alike

ASSUME Mode \in {"delete", "update"}
ASSUME Bug \in {"none", "noGrace", "earlyRetire", "acceptOld", "slowPlans",
                "restartTrust", "noQuiet", "ackAfterFail", "updNoTTL", "tightGrace",
                "lateLease"}
ASSUME Lease >= 1
\* A joining replica must stay write-only for longer than any proxy can still
\* trust a plan sent before the join: delivery (up to MaxDelay) plus trust
\* (PlanGrace). With whole time units and inclusive bounds that means one
\* more unit; Grace = PlanGrace + MaxDelay is violated (bug "tightGrace").
ASSUME Grace >= PlanGrace + MaxDelay + (IF Bug = "tightGrace" THEN 0 ELSE 1)

VARIABLES cache, casCtr, dbVer, ackVer, verCtr,
          role, epoch, roleAge, quietLeft, allLeft, sent, changes, ctlRestarts,
          inflight, plan, planAge, prxRestarts, failures,
          rpc, rsrv, rcas, rval, rstart, rcount,
          wpc, wver, wtodo, wcount

ctlVars == <<role, epoch, roleAge, quietLeft, allLeft, sent, changes, ctlRestarts>>
prxVars == <<plan, planAge, prxRestarts>>
rVars == <<rpc, rsrv, rcas, rval, rstart, rcount>>
wVars == <<wpc, wver, wtodo, wcount>>
vars == <<cache, casCtr, dbVer, ackVer, verCtr, ctlVars, inflight, prxVars, failures, rVars, wVars>>

None == [k |-> "none", v |-> 0, c |-> 0, life |-> 0]
\* A plan: epoch, Rep's role, "all" (maintain every server), and its age
\* since the controller sent it (orders resends of one epoch).
NoPlan == [ep |-> 0, role |-> "out", all |-> FALSE, age |-> 0]
Max(a, b) == IF a >= b THEN a ELSE b
LifeFor(s) == IF s = Home THEN Forever ELSE TTL
\* How long a retired replica stays in the write set, and how long a
\* restarted controller keeps replicas unreadable.
Drain == TTL + Grace + Lease

Init ==
  /\ cache = [s \in Servers |-> None]
  /\ casCtr = 0 /\ dbVer = 0 /\ ackVer = 0 /\ verCtr = 0
  /\ role = "out" /\ epoch = 1 /\ roleAge = 0 /\ quietLeft = 0 /\ allLeft = 0
  /\ sent = FALSE /\ changes = 0 /\ ctlRestarts = 0
  /\ inflight = [p \in Proxies |-> {}]
  /\ plan = [p \in Proxies |-> [NoPlan EXCEPT !.ep = 1]]
  /\ planAge = [p \in Proxies |-> 0] /\ prxRestarts = 0
  /\ failures = 0
  /\ rpc = [r \in Readers |-> "idle"] /\ rsrv = [r \in Readers |-> Home]
  /\ rcas = [r \in Readers |-> 0] /\ rval = [r \in Readers |-> 0]
  /\ rstart = [r \in Readers |-> 0] /\ rcount = [r \in Readers |-> 0]
  /\ wpc = [w \in Writers |-> "idle"] /\ wver = [w \in Writers |-> 0]
  /\ wtodo = [w \in Writers |-> {}] /\ wcount = [w \in Writers |-> 0]

(* ---------------------------- proxies ---------------------------------- *)
HasPlan(p) == plan[p].ep > 0
Trusted(p) == HasPlan(p) /\ planAge[p] <= PlanGrace
Newer(m, q) == m.ep > q.ep \/ (m.ep = q.ep /\ m.age < q.age)
ReadSet(p) == IF Trusted(p) /\ plan[p].role = "in" THEN Servers ELSE {Home}
WriteSet(p) ==
  CASE ~HasPlan(p) /\ Bug = "restartTrust" -> {Home}
    [] ~Trusted(p) \/ plan[p].all -> Servers
    [] plan[p].role \in {"joining", "in", "retiring"} -> Servers
    [] OTHER -> {Home}

Deliver(p) ==
  \E m \in inflight[p] :
    /\ inflight' = [inflight EXCEPT ![p] = @ \ {m}]
    /\ IF Newer(m, plan[p]) \/ Bug = "acceptOld"
       THEN /\ plan' = [plan EXCEPT ![p] = m]
            /\ planAge' = [planAge EXCEPT ![p] = 0]
       ELSE UNCHANGED <<plan, planAge>>
    /\ UNCHANGED <<cache, casCtr, dbVer, ackVer, verCtr, ctlVars, prxRestarts, failures>>
    /\ UNCHANGED rVars /\ UNCHANGED wVars

Lose(p) ==
  \E m \in inflight[p] :
    /\ inflight' = [inflight EXCEPT ![p] = @ \ {m}]
    /\ UNCHANGED <<cache, casCtr, dbVer, ackVer, verCtr, ctlVars, prxVars, failures>>
    /\ UNCHANGED rVars /\ UNCHANGED wVars

ProxyRestart(p) ==
  /\ prxRestarts < ProxyRestarts /\ HasPlan(p)
  /\ prxRestarts' = prxRestarts + 1
  /\ plan' = [plan EXCEPT ![p] = NoPlan] /\ planAge' = [planAge EXCEPT ![p] = 0]
  /\ UNCHANGED <<cache, casCtr, dbVer, ackVer, verCtr, ctlVars, inflight, failures>>
  /\ UNCHANGED rVars /\ UNCHANGED wVars

(* ---------------------------- controller ------------------------------- *)
Send(e, r) ==
  inflight' = [p \in Proxies |-> inflight[p] \cup {[ep |-> e, role |-> r, all |-> allLeft > 0, age |-> 0]}]

\* A role change: new epoch, published at once.
Change(r) ==
  /\ changes < MaxChanges /\ changes' = changes + 1
  /\ role' = r /\ roleAge' = 0 /\ epoch' = epoch + 1 /\ Send(epoch + 1, r)
  /\ UNCHANGED <<quietLeft, allLeft, sent, ctlRestarts>>

CJoin == role = "out" /\ Change("joining")
CIn == /\ role = "joining"
       /\ (roleAge >= Grace /\ quietLeft = 0) \/ Bug = "noGrace"
       /\ Change("in")
CRetire == role = "in" /\ Change("retiring")
COut == /\ role = "retiring"
        /\ roleAge >= Drain \/ Bug = "earlyRetire"
        /\ Change("out")

\* Periodic resend of the current plan (once per time unit).
CResend ==
  /\ ~sent /\ sent' = TRUE /\ Send(epoch, role)
  /\ UNCHANGED <<role, epoch, roleAge, quietLeft, allLeft, changes, ctlRestarts>>

\* The controller restarts and forgets Rep's role.
CRestart ==
  /\ ctlRestarts < CtlRestarts /\ ctlRestarts' = ctlRestarts + 1
  /\ role' = "out" /\ roleAge' = 0 /\ epoch' = epoch + 1
  /\ IF Bug = "noQuiet"
     THEN /\ UNCHANGED <<quietLeft, allLeft>>
          /\ inflight' = [p \in Proxies |-> inflight[p] \cup
                            {[ep |-> epoch + 1, role |-> "out", all |-> FALSE, age |-> 0]}]
     ELSE /\ quietLeft' = Drain /\ allLeft' = Grace
          /\ inflight' = [p \in Proxies |-> inflight[p] \cup
                            {[ep |-> epoch + 1, role |-> "out", all |-> TRUE, age |-> 0]}]
  /\ UNCHANGED <<sent, changes>>

Ctl(a) ==
  /\ a
  /\ UNCHANGED <<cache, casCtr, dbVer, ackVer, verCtr, prxVars, failures>>
  /\ UNCHANGED rVars /\ UNCHANGED wVars

(* ---------------------------- readers ---------------------------------- *)
RStart(r) ==
  /\ rpc[r] = "idle" /\ rcount[r] < MaxReads
  /\ \E p \in Proxies, s \in Servers : s \in ReadSet(p) /\ rsrv' = [rsrv EXCEPT ![r] = s]
  /\ rstart' = [rstart EXCEPT ![r] = ackVer]
  /\ rcount' = [rcount EXCEPT ![r] = @ + 1]
  /\ rpc' = [rpc EXCEPT ![r] = "mg"]
  /\ UNCHANGED <<cache, casCtr, dbVer, ackVer, verCtr, ctlVars, inflight, prxVars, failures,
                 rcas, rval>> /\ UNCHANGED wVars

RGet(r) ==
  /\ rpc[r] = "mg"
  /\ LET s == rsrv[r] IN
       CASE cache[s].k = "val" ->
              /\ rval' = [rval EXCEPT ![r] = cache[s].v]
              /\ rpc' = [rpc EXCEPT ![r] = "done"]
              /\ UNCHANGED <<cache, casCtr, rcas>>
         [] cache[s].k = "none" ->
              /\ casCtr' = casCtr + 1
              /\ cache' = [cache EXCEPT ![s] = [k |-> "ph", v |-> 0, c |-> casCtr + 1,
                                                 life |-> IF Bug = "lateLease" THEN LifeFor(s) ELSE Lease]]
              /\ rcas' = [rcas EXCEPT ![r] = casCtr + 1]
              /\ rpc' = [rpc EXCEPT ![r] = "dbFill"]
              /\ UNCHANGED rval
         [] cache[s].k = "ph" ->
              /\ rpc' = [rpc EXCEPT ![r] = "dbOnly"]
              /\ UNCHANGED <<cache, casCtr, rcas, rval>>
  /\ UNCHANGED <<dbVer, ackVer, verCtr, ctlVars, inflight, prxVars, failures,
                 rsrv, rstart, rcount>> /\ UNCHANGED wVars

RDb(r) ==
  /\ rpc[r] \in {"dbFill", "dbOnly"}
  /\ rval' = [rval EXCEPT ![r] = dbVer]
  /\ rpc' = [rpc EXCEPT ![r] = IF rpc[r] = "dbFill" THEN "fill" ELSE "done"]
  /\ UNCHANGED <<cache, casCtr, dbVer, ackVer, verCtr, ctlVars, inflight, prxVars, failures,
                 rsrv, rcas, rstart, rcount>> /\ UNCHANGED wVars

RFill(r) ==
  /\ rpc[r] = "fill"
  /\ LET s == rsrv[r] IN
       IF cache[s].k = "ph" /\ cache[s].c = rcas[r]
       THEN /\ casCtr' = casCtr + 1
            /\ cache' = [cache EXCEPT ![s] = [k |-> "val", v |-> rval[r], c |-> casCtr + 1, life |-> LifeFor(s)]]
       ELSE UNCHANGED <<cache, casCtr>>
  /\ rpc' = [rpc EXCEPT ![r] = "done"]
  /\ UNCHANGED <<dbVer, ackVer, verCtr, ctlVars, inflight, prxVars, failures,
                 rsrv, rcas, rval, rstart, rcount>> /\ UNCHANGED wVars

RNext(r) ==
  /\ rpc[r] = "done"
  /\ rpc' = [rpc EXCEPT ![r] = "idle"]
  /\ UNCHANGED <<cache, casCtr, dbVer, ackVer, verCtr, ctlVars, inflight, prxVars, failures,
                 rsrv, rcas, rval, rstart, rcount>> /\ UNCHANGED wVars

(* ---------------------------- writers ---------------------------------- *)
\* Commit to the database, then take the write set of the chosen proxy.
WCommit(w) ==
  /\ wpc[w] = "idle" /\ wcount[w] < MaxWrites
  /\ verCtr' = verCtr + 1 /\ wver' = [wver EXCEPT ![w] = verCtr + 1]
  /\ dbVer' = Max(dbVer, verCtr + 1)
  /\ \E p \in Proxies : wtodo' = [wtodo EXCEPT ![w] = WriteSet(p)]
  /\ wcount' = [wcount EXCEPT ![w] = @ + 1]
  /\ wpc' = [wpc EXCEPT ![w] = "copies"]
  /\ UNCHANGED <<cache, casCtr, ackVer, ctlVars, inflight, prxVars, failures>> /\ UNCHANGED rVars

\* Maintain one copy: delete it, or update it in place (version-guarded; a
\* lease placeholder is deleted because it carries no version).
WCopy(w) ==
  /\ wpc[w] = "copies"
  /\ \E s \in wtodo[w] :
       /\ wtodo' = [wtodo EXCEPT ![w] = @ \ {s}]
       /\ IF Mode = "delete" \/ cache[s].k = "ph"
          THEN cache' = [cache EXCEPT ![s] = None] /\ UNCHANGED casCtr
          ELSE IF cache[s].k = "val" /\ cache[s].v < wver[w]
               THEN /\ casCtr' = casCtr + 1
                    /\ cache' = [cache EXCEPT ![s] =
                         [k |-> "val", v |-> wver[w], c |-> casCtr + 1,
                          life |-> IF Bug = "updNoTTL" THEN Forever ELSE LifeFor(s)]]
               ELSE UNCHANGED <<cache, casCtr>>
  /\ UNCHANGED <<dbVer, ackVer, verCtr, ctlVars, inflight, prxVars, failures, wver, wcount, wpc>>
  /\ UNCHANGED rVars

\* An operation on a server fails (timeout); the copy may still be old.
WFail(w) ==
  /\ wpc[w] = "copies" /\ failures < Failures
  /\ \E s \in wtodo[w] :
       /\ failures' = failures + 1
       /\ wtodo' = [wtodo EXCEPT ![w] = @ \ {s}]
       /\ wpc' = [wpc EXCEPT ![w] = IF Bug = "ackAfterFail" THEN "copies" ELSE "failed"]
  /\ UNCHANGED <<cache, casCtr, dbVer, ackVer, verCtr, ctlVars, inflight, prxVars, wver, wcount>>
  /\ UNCHANGED rVars

WAck(w) ==
  /\ wpc[w] = "copies" /\ wtodo[w] = {}
  /\ ackVer' = Max(ackVer, wver[w])
  /\ wpc' = [wpc EXCEPT ![w] = "idle"]
  /\ UNCHANGED <<cache, casCtr, dbVer, verCtr, ctlVars, inflight, prxVars, failures, wver, wtodo, wcount>>
  /\ UNCHANGED rVars

\* A failed write is reported to the client and never acknowledged.
WGiveUp(w) ==
  /\ wpc[w] = "failed"
  /\ wpc' = [wpc EXCEPT ![w] = "idle"] /\ wtodo' = [wtodo EXCEPT ![w] = {}]
  /\ UNCHANGED <<cache, casCtr, dbVer, ackVer, verCtr, ctlVars, inflight, prxVars, failures, wver, wcount>>
  /\ UNCHANGED rVars

(* ---------------------------- time and environment --------------------- *)
\* One time unit passes: ages grow (capped), countdowns and copy lives shrink.
\* Plans older than MaxDelay are lost unless Bug = "slowPlans".
Tick ==
  /\ Bug = "lateLease" \/ \A r \in Readers : rpc[r] # "mg"
  /\ roleAge' = Cap(roleAge + 1, Drain)
  /\ quietLeft' = IF quietLeft > 0 THEN quietLeft - 1 ELSE 0
  /\ allLeft' = IF allLeft > 0 THEN allLeft - 1 ELSE 0
  /\ sent' = FALSE
  /\ planAge' = [p \in Proxies |-> Cap(planAge[p] + 1, PlanGrace + 1)]
  /\ plan' = [p \in Proxies |-> [plan[p] EXCEPT !.age = Cap(@ + 1, AgeCap)]]
  /\ inflight' = [p \in Proxies |->
       {[m EXCEPT !.age = Cap(m.age + 1, AgeCap)] :
          m \in {x \in inflight[p] : x.age < MaxDelay \/ Bug = "slowPlans"}}]
  /\ cache' = [s \in Servers |->
       IF cache[s].k = "none" \/ cache[s].life = Forever THEN cache[s]
       ELSE IF cache[s].life <= 1 THEN None ELSE [cache[s] EXCEPT !.life = @ - 1]]
  /\ UNCHANGED <<casCtr, dbVer, ackVer, verCtr, role, epoch, changes, ctlRestarts, prxRestarts, failures>>
  /\ UNCHANGED rVars /\ UNCHANGED wVars

Evict(s) ==
  /\ cache[s].k # "none"
  /\ cache' = [cache EXCEPT ![s] = None]
  /\ UNCHANGED <<casCtr, dbVer, ackVer, verCtr, ctlVars, inflight, prxVars, failures>>
  /\ UNCHANGED rVars /\ UNCHANGED wVars

Next ==
  \/ \E p \in Proxies : Deliver(p) \/ Lose(p) \/ ProxyRestart(p)
  \/ Ctl(CJoin) \/ Ctl(CIn) \/ Ctl(CRetire) \/ Ctl(COut) \/ Ctl(CResend) \/ Ctl(CRestart)
  \/ \E r \in Readers : RStart(r) \/ RGet(r) \/ RDb(r) \/ RFill(r) \/ RNext(r)
  \/ \E w \in Writers : WCommit(w) \/ WCopy(w) \/ WFail(w) \/ WAck(w) \/ WGiveUp(w)
  \/ Tick \/ \E s \in Servers : Evict(s)

Spec == Init /\ [][Next]_vars

FreshRead == \A r \in Readers : rpc[r] = "done" => rval[r] >= rstart[r]

Sym == Permutations(Proxies)

TypeOK ==
  /\ role \in {"out", "joining", "in", "retiring"}
  /\ \A s \in Servers : cache[s].k \in {"none", "ph", "val"}
  /\ dbVer >= ackVer
=============================================================================
