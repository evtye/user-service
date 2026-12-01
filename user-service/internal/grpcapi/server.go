package grpcapi

import (
	"context"
	"errors"
	"log/slog"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"

	pb "training/proto/users/v1"
	"training/user-service/internal/service"
)

type userServer struct {
	pb.UnimplementedUserServiceServer
	getUser func(context.Context, int32) (service.User, error)
}

func NewServer(getUser func(context.Context, int32) (service.User, error), logger *slog.Logger, logBodies bool) *grpc.Server {
	s := grpc.NewServer(grpc.UnaryInterceptor(observe(logger, logBodies)))
	pb.RegisterUserServiceServer(s, &userServer{getUser: getUser})
	reflection.Register(s)
	return s
}

func (s *userServer) GetUser(ctx context.Context, req *pb.GetUserRequest) (*pb.GetUserResponse, error) {
	user, err := s.getUser(ctx, req.GetId())
	if err != nil {
		switch {
		case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
			return nil, status.FromContextError(err).Err()
		case errors.Is(err, service.ErrInvalidInput):
			return nil, status.Error(codes.InvalidArgument, "Expected a positive integer id")
		case errors.Is(err, service.ErrUserNotFound):
			return nil, status.Error(codes.NotFound, "User not found")
		case errors.Is(err, service.ErrDatabaseUnavailable):
			return nil, status.Error(codes.Unavailable, "Database unavailable")
		default:
			return nil, status.Error(codes.Internal, "Internal server error")
		}
	}
	var role pb.Role
	switch user.Role {
	case "admin":
		role = pb.Role_ROLE_ADMIN
	case "employee":
		role = pb.Role_ROLE_EMPLOYEE
	default:
		return nil, status.Error(codes.Internal, "Internal server error")
	}
	return &pb.GetUserResponse{Id: user.ID, FirstName: user.FirstName, LastName: user.LastName, Email: user.Email, Role: role, IsActive: user.IsActive}, nil
}
