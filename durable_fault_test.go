package cronkit

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/locker"
	"github.com/alandtsang/cronkit/locker/memory"
	"github.com/alandtsang/cronkit/store"
)

type faultStore struct {
	store.Store
	renewErr error
	completeErr error
	completions int32
}

func (f *faultStore) GetJob(_ context.Context,k store.JobKey)(store.JobConfig,error){
	return store.JobConfig{Key:k,Enabled:true,Version:1,Concurrency:store.Allow},nil
}
func (f *faultStore) RenewClaim(context.Context,string,string,string,time.Duration)(time.Time,error){
	return time.Now().Add(time.Second),f.renewErr
}
func (f *faultStore) Complete(context.Context,store.Completion)error{
	atomic.AddInt32(&f.completions,1)
	return f.completeErr
}

type faultLocker struct{}
type faultLease struct{}
func (faultLocker) Acquire(context.Context,string,locker.AcquireOptions)(locker.Lease,error){return faultLease{},nil}
func (faultLease) Key()string{return "key"}
func (faultLease) Token()string{return "token"}
func (faultLease) Renew(context.Context,time.Duration)error{return locker.ErrLost}
func (faultLease) Release(context.Context)error{return nil}

type forbidFaultStore struct{*faultStore}
func (f forbidFaultStore) GetJob(ctx context.Context,k store.JobKey)(store.JobConfig,error){
	j,err:=f.faultStore.GetJob(ctx,k);j.Concurrency=store.Forbid;return j,err
}

func TestDurableLeaseLoss(t *testing.T){
	for _,jobLoss:=range []bool{false,true}{
		name:="claim";if jobLoss{name="job"}
		t.Run(name,func(t *testing.T){
			f:=&faultStore{}
			var s store.Store=f
			var l locker.Locker=memory.New()
			if jobLoss {s=forbidFaultStore{f};l=faultLocker{}} else {f.renewErr=store.ErrClaimLost}
			m,err:=NewDurable(DurableOptions{Store:s,Locker:l,Namespace:"ns",InstanceID:"worker",LeaseTTL:300*time.Millisecond})
			if err!=nil{t.Fatal(err)}
			cancelled:=false
			m.handlers["job"]=func(ctx context.Context)error{
				select{case <-ctx.Done():cancelled=true;return ctx.Err();case <-time.After(3*time.Second):return errors.New("lease cancellation missing")}
			}
			m.executeClaim(context.Background(),store.Claim{Trigger:store.Trigger{ID:"t",Job:store.JobKey{Namespace:"ns",Name:"job"},ConfigVersion:1},Token:"token"})
			if !cancelled || atomic.LoadInt32(&f.completions)!=0 {t.Fatal("lease loss must cancel handler and suppress completion")}
		})
	}
}

func TestDurableAmbiguousCompletion(t *testing.T){
	f:=&faultStore{completeErr:errors.New("connection lost after commit")}
	m,err:=NewDurable(DurableOptions{Store:f,Locker:memory.New(),Namespace:"ns",InstanceID:"worker",LeaseTTL:time.Hour})
	if err!=nil{t.Fatal(err)}
	calls:=0
	m.handlers["job"]=func(context.Context)error{calls++;return nil}
	m.executeClaim(context.Background(),store.Claim{Trigger:store.Trigger{ID:"t",Job:store.JobKey{Namespace:"ns",Name:"job"},ConfigVersion:1},Token:"token"})
	if calls!=1 || atomic.LoadInt32(&f.completions)!=1 {t.Fatal("ambiguous completion replayed")}
}
