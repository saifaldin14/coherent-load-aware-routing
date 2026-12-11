---- MODULE LookAsideDynamic_TTrace_1797003998 ----
EXTENDS Sequences, TLCExt, LookAsideDynamic, LookAsideDynamic_TEConstants, Toolbox, Naturals, TLC

_expression ==
    LET LookAsideDynamic_TEExpression == INSTANCE LookAsideDynamic_TEExpression
    IN LookAsideDynamic_TEExpression!expression
----

_trace ==
    LET LookAsideDynamic_TETrace == INSTANCE LookAsideDynamic_TETrace
    IN LookAsideDynamic_TETrace!trace
----

_inv ==
    ~(
        TLCGet("level") = Len(_TETrace)
        /\
        prxRestarts = (0)
        /\
        wcount = ((w1 :> 1))
        /\
        role = ("out")
        /\
        changes = (0)
        /\
        epoch = (1)
        /\
        allLeft = (0)
        /\
        rcas = ((r1 :> 1))
        /\
        planAge = ((p1 :> 2 @@ p2 :> 2))
        /\
        rval = ((r1 :> 0))
        /\
        plan = ((p1 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 4] @@ p2 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 4]))
        /\
        verCtr = (1)
        /\
        cache = ([home |-> [c |-> 2, k |-> "val", v |-> 0, life |-> 3], rep |-> [c |-> 0, k |-> "none", v |-> 0, life |-> 0]])
        /\
        failures = (1)
        /\
        rstart = ((r1 :> 1))
        /\
        rpc = ((r1 :> "done"))
        /\
        ctlRestarts = (0)
        /\
        dbVer = (1)
        /\
        wpc = ((w1 :> "idle"))
        /\
        sent = (FALSE)
        /\
        inflight = ((p1 :> {} @@ p2 :> {}))
        /\
        rsrv = ((r1 :> "home"))
        /\
        ackVer = (1)
        /\
        rcount = ((r1 :> 2))
        /\
        quietLeft = (0)
        /\
        casCtr = (2)
        /\
        roleAge = (4)
        /\
        wver = ((w1 :> 1))
        /\
        wtodo = ((w1 :> {}))
    )
----

_init ==
    /\ ackVer = _TETrace[1].ackVer
    /\ epoch = _TETrace[1].epoch
    /\ ctlRestarts = _TETrace[1].ctlRestarts
    /\ failures = _TETrace[1].failures
    /\ verCtr = _TETrace[1].verCtr
    /\ roleAge = _TETrace[1].roleAge
    /\ dbVer = _TETrace[1].dbVer
    /\ rcount = _TETrace[1].rcount
    /\ prxRestarts = _TETrace[1].prxRestarts
    /\ allLeft = _TETrace[1].allLeft
    /\ wtodo = _TETrace[1].wtodo
    /\ rpc = _TETrace[1].rpc
    /\ rsrv = _TETrace[1].rsrv
    /\ inflight = _TETrace[1].inflight
    /\ rval = _TETrace[1].rval
    /\ quietLeft = _TETrace[1].quietLeft
    /\ sent = _TETrace[1].sent
    /\ casCtr = _TETrace[1].casCtr
    /\ wver = _TETrace[1].wver
    /\ role = _TETrace[1].role
    /\ rstart = _TETrace[1].rstart
    /\ rcas = _TETrace[1].rcas
    /\ plan = _TETrace[1].plan
    /\ changes = _TETrace[1].changes
    /\ planAge = _TETrace[1].planAge
    /\ wpc = _TETrace[1].wpc
    /\ wcount = _TETrace[1].wcount
    /\ cache = _TETrace[1].cache
----

_next ==
    /\ \E i,j \in DOMAIN _TETrace:
        /\ \/ /\ j = i + 1
              /\ i = TLCGet("level")
        /\ ackVer  = _TETrace[i].ackVer
        /\ ackVer' = _TETrace[j].ackVer
        /\ epoch  = _TETrace[i].epoch
        /\ epoch' = _TETrace[j].epoch
        /\ ctlRestarts  = _TETrace[i].ctlRestarts
        /\ ctlRestarts' = _TETrace[j].ctlRestarts
        /\ failures  = _TETrace[i].failures
        /\ failures' = _TETrace[j].failures
        /\ verCtr  = _TETrace[i].verCtr
        /\ verCtr' = _TETrace[j].verCtr
        /\ roleAge  = _TETrace[i].roleAge
        /\ roleAge' = _TETrace[j].roleAge
        /\ dbVer  = _TETrace[i].dbVer
        /\ dbVer' = _TETrace[j].dbVer
        /\ rcount  = _TETrace[i].rcount
        /\ rcount' = _TETrace[j].rcount
        /\ prxRestarts  = _TETrace[i].prxRestarts
        /\ prxRestarts' = _TETrace[j].prxRestarts
        /\ allLeft  = _TETrace[i].allLeft
        /\ allLeft' = _TETrace[j].allLeft
        /\ wtodo  = _TETrace[i].wtodo
        /\ wtodo' = _TETrace[j].wtodo
        /\ rpc  = _TETrace[i].rpc
        /\ rpc' = _TETrace[j].rpc
        /\ rsrv  = _TETrace[i].rsrv
        /\ rsrv' = _TETrace[j].rsrv
        /\ inflight  = _TETrace[i].inflight
        /\ inflight' = _TETrace[j].inflight
        /\ rval  = _TETrace[i].rval
        /\ rval' = _TETrace[j].rval
        /\ quietLeft  = _TETrace[i].quietLeft
        /\ quietLeft' = _TETrace[j].quietLeft
        /\ sent  = _TETrace[i].sent
        /\ sent' = _TETrace[j].sent
        /\ casCtr  = _TETrace[i].casCtr
        /\ casCtr' = _TETrace[j].casCtr
        /\ wver  = _TETrace[i].wver
        /\ wver' = _TETrace[j].wver
        /\ role  = _TETrace[i].role
        /\ role' = _TETrace[j].role
        /\ rstart  = _TETrace[i].rstart
        /\ rstart' = _TETrace[j].rstart
        /\ rcas  = _TETrace[i].rcas
        /\ rcas' = _TETrace[j].rcas
        /\ plan  = _TETrace[i].plan
        /\ plan' = _TETrace[j].plan
        /\ changes  = _TETrace[i].changes
        /\ changes' = _TETrace[j].changes
        /\ planAge  = _TETrace[i].planAge
        /\ planAge' = _TETrace[j].planAge
        /\ wpc  = _TETrace[i].wpc
        /\ wpc' = _TETrace[j].wpc
        /\ wcount  = _TETrace[i].wcount
        /\ wcount' = _TETrace[j].wcount
        /\ cache  = _TETrace[i].cache
        /\ cache' = _TETrace[j].cache

\* Uncomment the ASSUME below to write the states of the error trace
\* to the given file in Json format. Note that you can pass any tuple
\* to `JsonSerialize`. For example, a sub-sequence of _TETrace.
    \* ASSUME
    \*     LET J == INSTANCE Json
    \*         IN J!JsonSerialize("LookAsideDynamic_TTrace_1797003998.json", _TETrace)

=============================================================================

 Note that you can extract this module `LookAsideDynamic_TEExpression`
  to a dedicated file to reuse `expression` (the module in the 
  dedicated `LookAsideDynamic_TEExpression.tla` file takes precedence 
  over the module `LookAsideDynamic_TEExpression` below).

---- MODULE LookAsideDynamic_TEExpression ----
EXTENDS Sequences, TLCExt, LookAsideDynamic, LookAsideDynamic_TEConstants, Toolbox, Naturals, TLC

expression == 
    [
        \* To hide variables of the `LookAsideDynamic` spec from the error trace,
        \* remove the variables below.  The trace will be written in the order
        \* of the fields of this record.
        ackVer |-> ackVer
        ,epoch |-> epoch
        ,ctlRestarts |-> ctlRestarts
        ,failures |-> failures
        ,verCtr |-> verCtr
        ,roleAge |-> roleAge
        ,dbVer |-> dbVer
        ,rcount |-> rcount
        ,prxRestarts |-> prxRestarts
        ,allLeft |-> allLeft
        ,wtodo |-> wtodo
        ,rpc |-> rpc
        ,rsrv |-> rsrv
        ,inflight |-> inflight
        ,rval |-> rval
        ,quietLeft |-> quietLeft
        ,sent |-> sent
        ,casCtr |-> casCtr
        ,wver |-> wver
        ,role |-> role
        ,rstart |-> rstart
        ,rcas |-> rcas
        ,plan |-> plan
        ,changes |-> changes
        ,planAge |-> planAge
        ,wpc |-> wpc
        ,wcount |-> wcount
        ,cache |-> cache
        
        \* Put additional constant-, state-, and action-level expressions here:
        \* ,_stateNumber |-> _TEPosition
        \* ,_ackVerUnchanged |-> ackVer = ackVer'
        
        \* Format the `ackVer` variable as Json value.
        \* ,_ackVerJson |->
        \*     LET J == INSTANCE Json
        \*     IN J!ToJson(ackVer)
        
        \* Lastly, you may build expressions over arbitrary sets of states by
        \* leveraging the _TETrace operator.  For example, this is how to
        \* count the number of times a spec variable changed up to the current
        \* state in the trace.
        \* ,_ackVerModCount |->
        \*     LET F[s \in DOMAIN _TETrace] ==
        \*         IF s = 1 THEN 0
        \*         ELSE IF _TETrace[s].ackVer # _TETrace[s-1].ackVer
        \*             THEN 1 + F[s-1] ELSE F[s-1]
        \*     IN F[_TEPosition - 1]
    ]

=============================================================================



Parsing and semantic processing can take forever if the trace below is long.
 In this case, it is advised to uncomment the module below to deserialize the
 trace from a generated binary file.

\*
\*---- MODULE LookAsideDynamic_TETrace ----
\*EXTENDS IOUtils, LookAsideDynamic, LookAsideDynamic_TEConstants, TLC
\*
\*trace == IODeserialize("LookAsideDynamic_TTrace_1797003998.bin", TRUE)
\*
\*=============================================================================
\*

---- MODULE LookAsideDynamic_TETrace ----
EXTENDS LookAsideDynamic, LookAsideDynamic_TEConstants, TLC

trace == 
    <<
    ([prxRestarts |-> 0,wcount |-> (w1 :> 0),role |-> "out",changes |-> 0,epoch |-> 1,allLeft |-> 0,rcas |-> (r1 :> 0),planAge |-> (p1 :> 0 @@ p2 :> 0),rval |-> (r1 :> 0),plan |-> (p1 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 0] @@ p2 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 0]),verCtr |-> 0,cache |-> [home |-> [c |-> 0, k |-> "none", v |-> 0, life |-> 0], rep |-> [c |-> 0, k |-> "none", v |-> 0, life |-> 0]],failures |-> 0,rstart |-> (r1 :> 0),rpc |-> (r1 :> "idle"),ctlRestarts |-> 0,dbVer |-> 0,wpc |-> (w1 :> "idle"),sent |-> FALSE,inflight |-> (p1 :> {} @@ p2 :> {}),rsrv |-> (r1 :> "home"),ackVer |-> 0,rcount |-> (r1 :> 0),quietLeft |-> 0,casCtr |-> 0,roleAge |-> 0,wver |-> (w1 :> 0),wtodo |-> (w1 :> {})]),
    ([prxRestarts |-> 0,wcount |-> (w1 :> 0),role |-> "out",changes |-> 0,epoch |-> 1,allLeft |-> 0,rcas |-> (r1 :> 0),planAge |-> (p1 :> 0 @@ p2 :> 0),rval |-> (r1 :> 0),plan |-> (p1 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 0] @@ p2 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 0]),verCtr |-> 0,cache |-> [home |-> [c |-> 0, k |-> "none", v |-> 0, life |-> 0], rep |-> [c |-> 0, k |-> "none", v |-> 0, life |-> 0]],failures |-> 0,rstart |-> (r1 :> 0),rpc |-> (r1 :> "mg"),ctlRestarts |-> 0,dbVer |-> 0,wpc |-> (w1 :> "idle"),sent |-> FALSE,inflight |-> (p1 :> {} @@ p2 :> {}),rsrv |-> (r1 :> "home"),ackVer |-> 0,rcount |-> (r1 :> 1),quietLeft |-> 0,casCtr |-> 0,roleAge |-> 0,wver |-> (w1 :> 0),wtodo |-> (w1 :> {})]),
    ([prxRestarts |-> 0,wcount |-> (w1 :> 0),role |-> "out",changes |-> 0,epoch |-> 1,allLeft |-> 0,rcas |-> (r1 :> 1),planAge |-> (p1 :> 0 @@ p2 :> 0),rval |-> (r1 :> 0),plan |-> (p1 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 0] @@ p2 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 0]),verCtr |-> 0,cache |-> [home |-> [c |-> 1, k |-> "ph", v |-> 0, life |-> 3], rep |-> [c |-> 0, k |-> "none", v |-> 0, life |-> 0]],failures |-> 0,rstart |-> (r1 :> 0),rpc |-> (r1 :> "dbFill"),ctlRestarts |-> 0,dbVer |-> 0,wpc |-> (w1 :> "idle"),sent |-> FALSE,inflight |-> (p1 :> {} @@ p2 :> {}),rsrv |-> (r1 :> "home"),ackVer |-> 0,rcount |-> (r1 :> 1),quietLeft |-> 0,casCtr |-> 1,roleAge |-> 0,wver |-> (w1 :> 0),wtodo |-> (w1 :> {})]),
    ([prxRestarts |-> 0,wcount |-> (w1 :> 0),role |-> "out",changes |-> 0,epoch |-> 1,allLeft |-> 0,rcas |-> (r1 :> 1),planAge |-> (p1 :> 0 @@ p2 :> 0),rval |-> (r1 :> 0),plan |-> (p1 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 0] @@ p2 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 0]),verCtr |-> 0,cache |-> [home |-> [c |-> 1, k |-> "ph", v |-> 0, life |-> 3], rep |-> [c |-> 0, k |-> "none", v |-> 0, life |-> 0]],failures |-> 0,rstart |-> (r1 :> 0),rpc |-> (r1 :> "dbFill"),ctlRestarts |-> 0,dbVer |-> 0,wpc |-> (w1 :> "idle"),sent |-> TRUE,inflight |-> (p1 :> {[role |-> "out", ep |-> 1, all |-> FALSE, age |-> 0]} @@ p2 :> {[role |-> "out", ep |-> 1, all |-> FALSE, age |-> 0]}),rsrv |-> (r1 :> "home"),ackVer |-> 0,rcount |-> (r1 :> 1),quietLeft |-> 0,casCtr |-> 1,roleAge |-> 0,wver |-> (w1 :> 0),wtodo |-> (w1 :> {})]),
    ([prxRestarts |-> 0,wcount |-> (w1 :> 0),role |-> "out",changes |-> 0,epoch |-> 1,allLeft |-> 0,rcas |-> (r1 :> 1),planAge |-> (p1 :> 0 @@ p2 :> 0),rval |-> (r1 :> 0),plan |-> (p1 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 0] @@ p2 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 0]),verCtr |-> 0,cache |-> [home |-> [c |-> 1, k |-> "ph", v |-> 0, life |-> 3], rep |-> [c |-> 0, k |-> "none", v |-> 0, life |-> 0]],failures |-> 0,rstart |-> (r1 :> 0),rpc |-> (r1 :> "dbFill"),ctlRestarts |-> 0,dbVer |-> 0,wpc |-> (w1 :> "idle"),sent |-> TRUE,inflight |-> (p1 :> {} @@ p2 :> {[role |-> "out", ep |-> 1, all |-> FALSE, age |-> 0]}),rsrv |-> (r1 :> "home"),ackVer |-> 0,rcount |-> (r1 :> 1),quietLeft |-> 0,casCtr |-> 1,roleAge |-> 0,wver |-> (w1 :> 0),wtodo |-> (w1 :> {})]),
    ([prxRestarts |-> 0,wcount |-> (w1 :> 0),role |-> "out",changes |-> 0,epoch |-> 1,allLeft |-> 0,rcas |-> (r1 :> 1),planAge |-> (p1 :> 1 @@ p2 :> 1),rval |-> (r1 :> 0),plan |-> (p1 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 1] @@ p2 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 1]),verCtr |-> 0,cache |-> [home |-> [c |-> 1, k |-> "ph", v |-> 0, life |-> 3], rep |-> [c |-> 0, k |-> "none", v |-> 0, life |-> 0]],failures |-> 0,rstart |-> (r1 :> 0),rpc |-> (r1 :> "dbFill"),ctlRestarts |-> 0,dbVer |-> 0,wpc |-> (w1 :> "idle"),sent |-> FALSE,inflight |-> (p1 :> {} @@ p2 :> {[role |-> "out", ep |-> 1, all |-> FALSE, age |-> 1]}),rsrv |-> (r1 :> "home"),ackVer |-> 0,rcount |-> (r1 :> 1),quietLeft |-> 0,casCtr |-> 1,roleAge |-> 1,wver |-> (w1 :> 0),wtodo |-> (w1 :> {})]),
    ([prxRestarts |-> 0,wcount |-> (w1 :> 0),role |-> "out",changes |-> 0,epoch |-> 1,allLeft |-> 0,rcas |-> (r1 :> 1),planAge |-> (p1 :> 2 @@ p2 :> 2),rval |-> (r1 :> 0),plan |-> (p1 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 2] @@ p2 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 2]),verCtr |-> 0,cache |-> [home |-> [c |-> 1, k |-> "ph", v |-> 0, life |-> 3], rep |-> [c |-> 0, k |-> "none", v |-> 0, life |-> 0]],failures |-> 0,rstart |-> (r1 :> 0),rpc |-> (r1 :> "dbFill"),ctlRestarts |-> 0,dbVer |-> 0,wpc |-> (w1 :> "idle"),sent |-> FALSE,inflight |-> (p1 :> {} @@ p2 :> {}),rsrv |-> (r1 :> "home"),ackVer |-> 0,rcount |-> (r1 :> 1),quietLeft |-> 0,casCtr |-> 1,roleAge |-> 2,wver |-> (w1 :> 0),wtodo |-> (w1 :> {})]),
    ([prxRestarts |-> 0,wcount |-> (w1 :> 0),role |-> "out",changes |-> 0,epoch |-> 1,allLeft |-> 0,rcas |-> (r1 :> 1),planAge |-> (p1 :> 2 @@ p2 :> 2),rval |-> (r1 :> 0),plan |-> (p1 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 2] @@ p2 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 2]),verCtr |-> 0,cache |-> [home |-> [c |-> 1, k |-> "ph", v |-> 0, life |-> 3], rep |-> [c |-> 0, k |-> "none", v |-> 0, life |-> 0]],failures |-> 0,rstart |-> (r1 :> 0),rpc |-> (r1 :> "dbFill"),ctlRestarts |-> 0,dbVer |-> 0,wpc |-> (w1 :> "idle"),sent |-> TRUE,inflight |-> (p1 :> {[role |-> "out", ep |-> 1, all |-> FALSE, age |-> 0]} @@ p2 :> {[role |-> "out", ep |-> 1, all |-> FALSE, age |-> 0]}),rsrv |-> (r1 :> "home"),ackVer |-> 0,rcount |-> (r1 :> 1),quietLeft |-> 0,casCtr |-> 1,roleAge |-> 2,wver |-> (w1 :> 0),wtodo |-> (w1 :> {})]),
    ([prxRestarts |-> 0,wcount |-> (w1 :> 0),role |-> "out",changes |-> 0,epoch |-> 1,allLeft |-> 0,rcas |-> (r1 :> 1),planAge |-> (p1 :> 2 @@ p2 :> 2),rval |-> (r1 :> 0),plan |-> (p1 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 2] @@ p2 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 2]),verCtr |-> 0,cache |-> [home |-> [c |-> 1, k |-> "ph", v |-> 0, life |-> 3], rep |-> [c |-> 0, k |-> "none", v |-> 0, life |-> 0]],failures |-> 0,rstart |-> (r1 :> 0),rpc |-> (r1 :> "fill"),ctlRestarts |-> 0,dbVer |-> 0,wpc |-> (w1 :> "idle"),sent |-> TRUE,inflight |-> (p1 :> {[role |-> "out", ep |-> 1, all |-> FALSE, age |-> 0]} @@ p2 :> {[role |-> "out", ep |-> 1, all |-> FALSE, age |-> 0]}),rsrv |-> (r1 :> "home"),ackVer |-> 0,rcount |-> (r1 :> 1),quietLeft |-> 0,casCtr |-> 1,roleAge |-> 2,wver |-> (w1 :> 0),wtodo |-> (w1 :> {})]),
    ([prxRestarts |-> 0,wcount |-> (w1 :> 1),role |-> "out",changes |-> 0,epoch |-> 1,allLeft |-> 0,rcas |-> (r1 :> 1),planAge |-> (p1 :> 2 @@ p2 :> 2),rval |-> (r1 :> 0),plan |-> (p1 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 2] @@ p2 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 2]),verCtr |-> 1,cache |-> [home |-> [c |-> 1, k |-> "ph", v |-> 0, life |-> 3], rep |-> [c |-> 0, k |-> "none", v |-> 0, life |-> 0]],failures |-> 0,rstart |-> (r1 :> 0),rpc |-> (r1 :> "fill"),ctlRestarts |-> 0,dbVer |-> 1,wpc |-> (w1 :> "copies"),sent |-> TRUE,inflight |-> (p1 :> {[role |-> "out", ep |-> 1, all |-> FALSE, age |-> 0]} @@ p2 :> {[role |-> "out", ep |-> 1, all |-> FALSE, age |-> 0]}),rsrv |-> (r1 :> "home"),ackVer |-> 0,rcount |-> (r1 :> 1),quietLeft |-> 0,casCtr |-> 1,roleAge |-> 2,wver |-> (w1 :> 1),wtodo |-> (w1 :> {"home", "rep"})]),
    ([prxRestarts |-> 0,wcount |-> (w1 :> 1),role |-> "out",changes |-> 0,epoch |-> 1,allLeft |-> 0,rcas |-> (r1 :> 1),planAge |-> (p1 :> 2 @@ p2 :> 2),rval |-> (r1 :> 0),plan |-> (p1 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 2] @@ p2 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 2]),verCtr |-> 1,cache |-> [home |-> [c |-> 1, k |-> "ph", v |-> 0, life |-> 3], rep |-> [c |-> 0, k |-> "none", v |-> 0, life |-> 0]],failures |-> 0,rstart |-> (r1 :> 0),rpc |-> (r1 :> "fill"),ctlRestarts |-> 0,dbVer |-> 1,wpc |-> (w1 :> "copies"),sent |-> TRUE,inflight |-> (p1 :> {[role |-> "out", ep |-> 1, all |-> FALSE, age |-> 0]} @@ p2 :> {}),rsrv |-> (r1 :> "home"),ackVer |-> 0,rcount |-> (r1 :> 1),quietLeft |-> 0,casCtr |-> 1,roleAge |-> 2,wver |-> (w1 :> 1),wtodo |-> (w1 :> {"home", "rep"})]),
    ([prxRestarts |-> 0,wcount |-> (w1 :> 1),role |-> "out",changes |-> 0,epoch |-> 1,allLeft |-> 0,rcas |-> (r1 :> 1),planAge |-> (p1 :> 2 @@ p2 :> 2),rval |-> (r1 :> 0),plan |-> (p1 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 2] @@ p2 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 2]),verCtr |-> 1,cache |-> [home |-> [c |-> 1, k |-> "ph", v |-> 0, life |-> 3], rep |-> [c |-> 0, k |-> "none", v |-> 0, life |-> 0]],failures |-> 1,rstart |-> (r1 :> 0),rpc |-> (r1 :> "fill"),ctlRestarts |-> 0,dbVer |-> 1,wpc |-> (w1 :> "copies"),sent |-> TRUE,inflight |-> (p1 :> {[role |-> "out", ep |-> 1, all |-> FALSE, age |-> 0]} @@ p2 :> {}),rsrv |-> (r1 :> "home"),ackVer |-> 0,rcount |-> (r1 :> 1),quietLeft |-> 0,casCtr |-> 1,roleAge |-> 2,wver |-> (w1 :> 1),wtodo |-> (w1 :> {"rep"})]),
    ([prxRestarts |-> 0,wcount |-> (w1 :> 1),role |-> "out",changes |-> 0,epoch |-> 1,allLeft |-> 0,rcas |-> (r1 :> 1),planAge |-> (p1 :> 2 @@ p2 :> 2),rval |-> (r1 :> 0),plan |-> (p1 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 2] @@ p2 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 2]),verCtr |-> 1,cache |-> [home |-> [c |-> 1, k |-> "ph", v |-> 0, life |-> 3], rep |-> [c |-> 0, k |-> "none", v |-> 0, life |-> 0]],failures |-> 1,rstart |-> (r1 :> 0),rpc |-> (r1 :> "fill"),ctlRestarts |-> 0,dbVer |-> 1,wpc |-> (w1 :> "copies"),sent |-> TRUE,inflight |-> (p1 :> {[role |-> "out", ep |-> 1, all |-> FALSE, age |-> 0]} @@ p2 :> {}),rsrv |-> (r1 :> "home"),ackVer |-> 0,rcount |-> (r1 :> 1),quietLeft |-> 0,casCtr |-> 1,roleAge |-> 2,wver |-> (w1 :> 1),wtodo |-> (w1 :> {})]),
    ([prxRestarts |-> 0,wcount |-> (w1 :> 1),role |-> "out",changes |-> 0,epoch |-> 1,allLeft |-> 0,rcas |-> (r1 :> 1),planAge |-> (p1 :> 2 @@ p2 :> 2),rval |-> (r1 :> 0),plan |-> (p1 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 2] @@ p2 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 2]),verCtr |-> 1,cache |-> [home |-> [c |-> 2, k |-> "val", v |-> 0, life |-> 3], rep |-> [c |-> 0, k |-> "none", v |-> 0, life |-> 0]],failures |-> 1,rstart |-> (r1 :> 0),rpc |-> (r1 :> "done"),ctlRestarts |-> 0,dbVer |-> 1,wpc |-> (w1 :> "copies"),sent |-> TRUE,inflight |-> (p1 :> {[role |-> "out", ep |-> 1, all |-> FALSE, age |-> 0]} @@ p2 :> {}),rsrv |-> (r1 :> "home"),ackVer |-> 0,rcount |-> (r1 :> 1),quietLeft |-> 0,casCtr |-> 2,roleAge |-> 2,wver |-> (w1 :> 1),wtodo |-> (w1 :> {})]),
    ([prxRestarts |-> 0,wcount |-> (w1 :> 1),role |-> "out",changes |-> 0,epoch |-> 1,allLeft |-> 0,rcas |-> (r1 :> 1),planAge |-> (p1 :> 2 @@ p2 :> 2),rval |-> (r1 :> 0),plan |-> (p1 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 2] @@ p2 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 2]),verCtr |-> 1,cache |-> [home |-> [c |-> 2, k |-> "val", v |-> 0, life |-> 3], rep |-> [c |-> 0, k |-> "none", v |-> 0, life |-> 0]],failures |-> 1,rstart |-> (r1 :> 0),rpc |-> (r1 :> "done"),ctlRestarts |-> 0,dbVer |-> 1,wpc |-> (w1 :> "idle"),sent |-> TRUE,inflight |-> (p1 :> {[role |-> "out", ep |-> 1, all |-> FALSE, age |-> 0]} @@ p2 :> {}),rsrv |-> (r1 :> "home"),ackVer |-> 1,rcount |-> (r1 :> 1),quietLeft |-> 0,casCtr |-> 2,roleAge |-> 2,wver |-> (w1 :> 1),wtodo |-> (w1 :> {})]),
    ([prxRestarts |-> 0,wcount |-> (w1 :> 1),role |-> "out",changes |-> 0,epoch |-> 1,allLeft |-> 0,rcas |-> (r1 :> 1),planAge |-> (p1 :> 2 @@ p2 :> 2),rval |-> (r1 :> 0),plan |-> (p1 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 2] @@ p2 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 2]),verCtr |-> 1,cache |-> [home |-> [c |-> 2, k |-> "val", v |-> 0, life |-> 3], rep |-> [c |-> 0, k |-> "none", v |-> 0, life |-> 0]],failures |-> 1,rstart |-> (r1 :> 0),rpc |-> (r1 :> "done"),ctlRestarts |-> 0,dbVer |-> 1,wpc |-> (w1 :> "idle"),sent |-> TRUE,inflight |-> (p1 :> {} @@ p2 :> {}),rsrv |-> (r1 :> "home"),ackVer |-> 1,rcount |-> (r1 :> 1),quietLeft |-> 0,casCtr |-> 2,roleAge |-> 2,wver |-> (w1 :> 1),wtodo |-> (w1 :> {})]),
    ([prxRestarts |-> 0,wcount |-> (w1 :> 1),role |-> "out",changes |-> 0,epoch |-> 1,allLeft |-> 0,rcas |-> (r1 :> 1),planAge |-> (p1 :> 2 @@ p2 :> 2),rval |-> (r1 :> 0),plan |-> (p1 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 2] @@ p2 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 2]),verCtr |-> 1,cache |-> [home |-> [c |-> 2, k |-> "val", v |-> 0, life |-> 3], rep |-> [c |-> 0, k |-> "none", v |-> 0, life |-> 0]],failures |-> 1,rstart |-> (r1 :> 0),rpc |-> (r1 :> "idle"),ctlRestarts |-> 0,dbVer |-> 1,wpc |-> (w1 :> "idle"),sent |-> TRUE,inflight |-> (p1 :> {} @@ p2 :> {}),rsrv |-> (r1 :> "home"),ackVer |-> 1,rcount |-> (r1 :> 1),quietLeft |-> 0,casCtr |-> 2,roleAge |-> 2,wver |-> (w1 :> 1),wtodo |-> (w1 :> {})]),
    ([prxRestarts |-> 0,wcount |-> (w1 :> 1),role |-> "out",changes |-> 0,epoch |-> 1,allLeft |-> 0,rcas |-> (r1 :> 1),planAge |-> (p1 :> 2 @@ p2 :> 2),rval |-> (r1 :> 0),plan |-> (p1 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 3] @@ p2 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 3]),verCtr |-> 1,cache |-> [home |-> [c |-> 2, k |-> "val", v |-> 0, life |-> 3], rep |-> [c |-> 0, k |-> "none", v |-> 0, life |-> 0]],failures |-> 1,rstart |-> (r1 :> 0),rpc |-> (r1 :> "idle"),ctlRestarts |-> 0,dbVer |-> 1,wpc |-> (w1 :> "idle"),sent |-> FALSE,inflight |-> (p1 :> {} @@ p2 :> {}),rsrv |-> (r1 :> "home"),ackVer |-> 1,rcount |-> (r1 :> 1),quietLeft |-> 0,casCtr |-> 2,roleAge |-> 3,wver |-> (w1 :> 1),wtodo |-> (w1 :> {})]),
    ([prxRestarts |-> 0,wcount |-> (w1 :> 1),role |-> "out",changes |-> 0,epoch |-> 1,allLeft |-> 0,rcas |-> (r1 :> 1),planAge |-> (p1 :> 2 @@ p2 :> 2),rval |-> (r1 :> 0),plan |-> (p1 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 4] @@ p2 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 4]),verCtr |-> 1,cache |-> [home |-> [c |-> 2, k |-> "val", v |-> 0, life |-> 3], rep |-> [c |-> 0, k |-> "none", v |-> 0, life |-> 0]],failures |-> 1,rstart |-> (r1 :> 0),rpc |-> (r1 :> "idle"),ctlRestarts |-> 0,dbVer |-> 1,wpc |-> (w1 :> "idle"),sent |-> FALSE,inflight |-> (p1 :> {} @@ p2 :> {}),rsrv |-> (r1 :> "home"),ackVer |-> 1,rcount |-> (r1 :> 1),quietLeft |-> 0,casCtr |-> 2,roleAge |-> 4,wver |-> (w1 :> 1),wtodo |-> (w1 :> {})]),
    ([prxRestarts |-> 0,wcount |-> (w1 :> 1),role |-> "out",changes |-> 0,epoch |-> 1,allLeft |-> 0,rcas |-> (r1 :> 1),planAge |-> (p1 :> 2 @@ p2 :> 2),rval |-> (r1 :> 0),plan |-> (p1 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 4] @@ p2 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 4]),verCtr |-> 1,cache |-> [home |-> [c |-> 2, k |-> "val", v |-> 0, life |-> 3], rep |-> [c |-> 0, k |-> "none", v |-> 0, life |-> 0]],failures |-> 1,rstart |-> (r1 :> 1),rpc |-> (r1 :> "mg"),ctlRestarts |-> 0,dbVer |-> 1,wpc |-> (w1 :> "idle"),sent |-> FALSE,inflight |-> (p1 :> {} @@ p2 :> {}),rsrv |-> (r1 :> "home"),ackVer |-> 1,rcount |-> (r1 :> 2),quietLeft |-> 0,casCtr |-> 2,roleAge |-> 4,wver |-> (w1 :> 1),wtodo |-> (w1 :> {})]),
    ([prxRestarts |-> 0,wcount |-> (w1 :> 1),role |-> "out",changes |-> 0,epoch |-> 1,allLeft |-> 0,rcas |-> (r1 :> 1),planAge |-> (p1 :> 2 @@ p2 :> 2),rval |-> (r1 :> 0),plan |-> (p1 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 4] @@ p2 :> [role |-> "out", ep |-> 1, all |-> FALSE, age |-> 4]),verCtr |-> 1,cache |-> [home |-> [c |-> 2, k |-> "val", v |-> 0, life |-> 3], rep |-> [c |-> 0, k |-> "none", v |-> 0, life |-> 0]],failures |-> 1,rstart |-> (r1 :> 1),rpc |-> (r1 :> "done"),ctlRestarts |-> 0,dbVer |-> 1,wpc |-> (w1 :> "idle"),sent |-> FALSE,inflight |-> (p1 :> {} @@ p2 :> {}),rsrv |-> (r1 :> "home"),ackVer |-> 1,rcount |-> (r1 :> 2),quietLeft |-> 0,casCtr |-> 2,roleAge |-> 4,wver |-> (w1 :> 1),wtodo |-> (w1 :> {})])
    >>
----


=============================================================================

---- MODULE LookAsideDynamic_TEConstants ----
EXTENDS LookAsideDynamic

CONSTANTS p1, p2, r1, w1

=============================================================================

---- CONFIG LookAsideDynamic_TTrace_1797003998 ----
CONSTANTS
    Proxies = { p1 , p2 }
    Readers = { r1 }
    Writers = { w1 }
    Mode = "delete"
    Bug = "ackAfterFail"
    Grace = 3
    PlanGrace = 1
    MaxDelay = 1
    TTL = 2
    MaxReads = 2
    MaxWrites = 1
    MaxChanges = 0
    Failures = 1
    ProxyRestarts = 0
    CtlRestarts = 0
    p1 = p1
    r1 = r1
    w1 = w1
    p2 = p2

INVARIANT
    _inv

CHECK_DEADLOCK
    \* CHECK_DEADLOCK off because of PROPERTY or INVARIANT above.
    FALSE

INIT
    _init

NEXT
    _next

CONSTANT
    _TETrace <- _trace

ALIAS
    _expression
=============================================================================
\* Generated on Fri Dec 11 10:46:41 EST 2026