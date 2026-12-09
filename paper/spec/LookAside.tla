---------------------------- MODULE LookAside ----------------------------
(***************************************************************************)
(* The look-aside cache protocol of the selective router, for one key.     *)
(*                                                                         *)
(* Cache servers hold, per key, nothing, a lease placeholder ("ph", made   *)
(* by a meta-get with vivify) or a value with a version.  Every change of  *)
(* an item gives it a fresh CAS token.  The database keeps the highest     *)
(* version written.                                                        *)
(*                                                                         *)
(* Readers pick a server in ReadFrom.  A hit returns the cached version.  *)
(* A miss that creates the placeholder wins the lease: the reader reads   *)
(* the database and fills with a CAS-guarded set.  A miss that finds a     *)
(* placeholder reads the database without filling.                         *)
(*                                                                         *)
(* Writers take a new version, commit it to the database, then handle      *)
(* every server in Copies: delete the item (treatment D), or update it in  *)
(* place (treatments U and R): read the item and its CAS token; nothing to *)
(* do if it is absent or already as new; delete a placeholder; otherwise  *)
(* store the new version conditionally on the token, retrying on conflict. *)
(* Mode "mixed" lets every write choose delete or update, as when the     *)
(* controller changes a key's treatment.  The write is acknowledged after *)
(* all copies are handled.  Items can be evicted (or the server restarted *)
(* empty) at any time.                                                     *)
(*                                                                         *)
(* FreshRead: a read returns no version older than one acknowledged       *)
(* before the read started.                                                *)
(*                                                                         *)
(* Bug selects a known-wrong variant that must violate FreshRead:          *)
(*   "phOverwrite" the update path overwrites a lease placeholder          *)
(*   "ackEarly"    the write is acknowledged before copies are handled     *)
(* and the naive load-balanced deployment is Copies a strict subset of   *)
(* ReadFrom (reads spread to servers the writer does not invalidate).     *)
(***************************************************************************)
EXTENDS Naturals, FiniteSets

CONSTANTS Servers, Readers, Writers, Copies, ReadFrom, Mode, Bug, MaxReads

ASSUME Copies \subseteq Servers /\ ReadFrom \subseteq Servers
ASSUME Mode \in {"delete", "update", "mixed"}
ASSUME Bug \in {"none", "phOverwrite", "ackEarly"}

VARIABLES cache, casCtr, dbVer, ackVer, verCtr,
          rpc, rsrv, rcas, rval, rstart, rcount,
          wpc, wver, wtodo, wcur, wsnap, wdel

vars == <<cache, casCtr, dbVer, ackVer, verCtr, rpc, rsrv, rcas, rval, rstart, rcount,
          wpc, wver, wtodo, wcur, wsnap, wdel>>
WVars == <<wpc, wver, wtodo, wcur, wsnap, wdel>>
RVars == <<rpc, rsrv, rcas, rval, rstart, rcount>>

None == [k |-> "none", v |-> 0, c |-> 0]
Max(a, b) == IF a >= b THEN a ELSE b

Init ==
  /\ cache = [s \in Servers |-> None]
  /\ casCtr = 0 /\ dbVer = 0 /\ ackVer = 0 /\ verCtr = 0
  /\ rpc = [r \in Readers |-> "idle"]
  /\ rsrv = [r \in Readers |-> CHOOSE s \in ReadFrom : TRUE]
  /\ rcas = [r \in Readers |-> 0]
  /\ rval = [r \in Readers |-> 0]
  /\ rstart = [r \in Readers |-> 0]
  /\ rcount = [r \in Readers |-> 0]
  /\ wpc = [w \in Writers |-> "idle"]
  /\ wver = [w \in Writers |-> 0]
  /\ wtodo = [w \in Writers |-> {}]
  /\ wcur = [w \in Writers |-> CHOOSE s \in Servers : TRUE]
  /\ wsnap = [w \in Writers |-> None]
  /\ wdel = [w \in Writers |-> TRUE]

(* ---------------------------- readers ---------------------------------- *)
RStart(r) ==
  /\ rpc[r] = "idle" /\ rcount[r] < MaxReads
  /\ \E s \in ReadFrom : rsrv' = [rsrv EXCEPT ![r] = s]
  /\ rstart' = [rstart EXCEPT ![r] = ackVer]
  /\ rcount' = [rcount EXCEPT ![r] = @ + 1]
  /\ rpc' = [rpc EXCEPT ![r] = "mg"]
  /\ UNCHANGED <<cache, casCtr, dbVer, ackVer, verCtr, rcas, rval>> /\ UNCHANGED WVars

RGet(r) ==
  /\ rpc[r] = "mg"
  /\ LET s == rsrv[r] IN
       CASE cache[s].k = "val" ->
              /\ rval' = [rval EXCEPT ![r] = cache[s].v]
              /\ rpc' = [rpc EXCEPT ![r] = "done"]
              /\ UNCHANGED <<cache, casCtr, rcas>>
         [] cache[s].k = "none" ->
              /\ casCtr' = casCtr + 1
              /\ cache' = [cache EXCEPT ![s] = [k |-> "ph", v |-> 0, c |-> casCtr + 1]]
              /\ rcas' = [rcas EXCEPT ![r] = casCtr + 1]
              /\ rpc' = [rpc EXCEPT ![r] = "dbFill"]
              /\ UNCHANGED rval
         [] cache[s].k = "ph" ->
              /\ rpc' = [rpc EXCEPT ![r] = "dbOnly"]
              /\ UNCHANGED <<cache, casCtr, rcas, rval>>
  /\ UNCHANGED <<dbVer, ackVer, verCtr, rsrv, rstart, rcount>> /\ UNCHANGED WVars

RDb(r) ==
  /\ rpc[r] \in {"dbFill", "dbOnly"}
  /\ rval' = [rval EXCEPT ![r] = dbVer]
  /\ rpc' = [rpc EXCEPT ![r] = IF rpc[r] = "dbFill" THEN "fill" ELSE "done"]
  /\ UNCHANGED <<cache, casCtr, dbVer, ackVer, verCtr, rsrv, rcas, rstart, rcount>> /\ UNCHANGED WVars

RFill(r) ==
  /\ rpc[r] = "fill"
  /\ LET s == rsrv[r] IN
       IF cache[s].k = "ph" /\ cache[s].c = rcas[r]
       THEN /\ casCtr' = casCtr + 1
            /\ cache' = [cache EXCEPT ![s] = [k |-> "val", v |-> rval[r], c |-> casCtr + 1]]
       ELSE UNCHANGED <<cache, casCtr>>
  /\ rpc' = [rpc EXCEPT ![r] = "done"]
  /\ UNCHANGED <<dbVer, ackVer, verCtr, rsrv, rcas, rval, rstart, rcount>> /\ UNCHANGED WVars

RNext(r) ==
  /\ rpc[r] = "done"
  /\ rpc' = [rpc EXCEPT ![r] = "idle"]
  /\ UNCHANGED <<cache, casCtr, dbVer, ackVer, verCtr, rsrv, rcas, rval, rstart, rcount>> /\ UNCHANGED WVars

(* ---------------------------- writers ---------------------------------- *)
WStart(w) ==
  /\ wpc[w] = "idle"
  /\ verCtr' = verCtr + 1
  /\ wver' = [wver EXCEPT ![w] = verCtr + 1]
  /\ \E d \in (CASE Mode = "delete" -> {TRUE} [] Mode = "update" -> {FALSE} [] OTHER -> {TRUE, FALSE}) :
       wdel' = [wdel EXCEPT ![w] = d]
  /\ wpc' = [wpc EXCEPT ![w] = "commit"]
  /\ UNCHANGED <<cache, casCtr, dbVer, ackVer, wtodo, wcur, wsnap>> /\ UNCHANGED RVars

WCommit(w) ==
  /\ wpc[w] = "commit"
  /\ dbVer' = Max(dbVer, wver[w])
  /\ wtodo' = [wtodo EXCEPT ![w] = Copies]
  /\ IF Bug = "ackEarly"
     THEN /\ ackVer' = Max(ackVer, wver[w])
          /\ wpc' = [wpc EXCEPT ![w] = "copiesNoAck"]
     ELSE /\ wpc' = [wpc EXCEPT ![w] = "copies"]
          /\ UNCHANGED ackVer
  /\ UNCHANGED <<cache, casCtr, verCtr, wver, wcur, wsnap, wdel>> /\ UNCHANGED RVars

\* Next copy: delete it, or take a snapshot (first step of an update).
WCopy(w) ==
  /\ wpc[w] \in {"copies", "copiesNoAck"} /\ wtodo[w] # {}
  /\ \E s \in wtodo[w] :
       IF wdel[w]
       THEN /\ cache' = [cache EXCEPT ![s] = None]
            /\ wtodo' = [wtodo EXCEPT ![w] = @ \ {s}]
            /\ UNCHANGED <<casCtr, wpc, wcur, wsnap>>
       ELSE /\ wcur' = [wcur EXCEPT ![w] = s]
            /\ wsnap' = [wsnap EXCEPT ![w] = cache[s]]
            /\ wpc' = [wpc EXCEPT ![w] = IF wpc[w] = "copies" THEN "upd" ELSE "updNoAck"]
            /\ UNCHANGED <<cache, casCtr, wtodo>>
  /\ UNCHANGED <<dbVer, ackVer, verCtr, wver, wdel>> /\ UNCHANGED RVars

\* Second step of an update, on the snapshot taken by WCopy.
WUpd(w) ==
  /\ wpc[w] \in {"upd", "updNoAck"}
  /\ LET s == wcur[w]
         snap == wsnap[w]
     IN
       CASE snap.k = "none" \/ (snap.k = "val" /\ snap.v >= wver[w]) ->
              /\ wtodo' = [wtodo EXCEPT ![w] = @ \ {s}]
              /\ UNCHANGED <<cache, casCtr>>
         [] snap.k = "ph" /\ Bug # "phOverwrite" ->
              \* a placeholder carries no version: delete it
              /\ cache' = [cache EXCEPT ![s] = None]
              /\ wtodo' = [wtodo EXCEPT ![w] = @ \ {s}]
              /\ UNCHANGED casCtr
         [] OTHER ->
              IF cache[s].k # "none" /\ cache[s].c = snap.c
              THEN /\ casCtr' = casCtr + 1
                   /\ cache' = [cache EXCEPT ![s] = [k |-> "val", v |-> wver[w], c |-> casCtr + 1]]
                   /\ wtodo' = [wtodo EXCEPT ![w] = @ \ {s}]
              ELSE UNCHANGED <<cache, casCtr, wtodo>>   \* conflict: read again
  /\ wpc' = [wpc EXCEPT ![w] = IF wpc[w] = "upd" THEN "copies" ELSE "copiesNoAck"]
  /\ UNCHANGED <<dbVer, ackVer, verCtr, wver, wcur, wsnap, wdel>> /\ UNCHANGED RVars

WAck(w) ==
  /\ wpc[w] \in {"copies", "copiesNoAck"} /\ wtodo[w] = {}
  /\ ackVer' = IF wpc[w] = "copies" THEN Max(ackVer, wver[w]) ELSE ackVer
  /\ wpc' = [wpc EXCEPT ![w] = "done"]
  /\ UNCHANGED <<cache, casCtr, dbVer, verCtr, wver, wtodo, wcur, wsnap, wdel>> /\ UNCHANGED RVars

(* ---------------------------- environment ------------------------------ *)
Evict(s) ==
  /\ cache[s].k # "none"
  /\ cache' = [cache EXCEPT ![s] = None]
  /\ UNCHANGED <<casCtr, dbVer, ackVer, verCtr>> /\ UNCHANGED RVars /\ UNCHANGED WVars

Next ==
  \/ \E r \in Readers : RStart(r) \/ RGet(r) \/ RDb(r) \/ RFill(r) \/ RNext(r)
  \/ \E w \in Writers : WStart(w) \/ WCommit(w) \/ WCopy(w) \/ WUpd(w) \/ WAck(w)
  \/ \E s \in Servers : Evict(s)

Spec == Init /\ [][Next]_vars

FreshRead == \A r \in Readers : rpc[r] = "done" => rval[r] >= rstart[r]

TypeOK ==
  /\ \A s \in Servers : cache[s].k \in {"none", "ph", "val"}
  /\ dbVer >= ackVer
=============================================================================
