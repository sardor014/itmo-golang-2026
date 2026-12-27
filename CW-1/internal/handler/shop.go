package handler

import (
	"log/slog"
	"net/http"
	"strconv"

	"example.com/order-service/internal/order"
	"example.com/order-service/internal/pb"
	"example.com/order-service/internal/shop"
	"github.com/go-chi/chi/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Gateway struct {
	Auth    *Auth
	Catalog pb.CatalogClient
	Cart    pb.CartClient
}

func (g *Gateway) products(w http.ResponseWriter, r *http.Request) {
	list, err := g.Catalog.List(r.Context(), &pb.Empty{})
	if err != nil {
		writeRPCError(w, err)
		return
	}
	writeJSON(w, 200, list.Products)
}

func (g *Gateway) product(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, 400, "invalid product id", "INVALID_ID")
		return
	}
	product, err := g.Catalog.Get(r.Context(), &pb.ProductID{Id: id})
	if err != nil {
		writeRPCError(w, err)
		return
	}
	writeJSON(w, 200, product)
}

func writeCart(w http.ResponseWriter, cart *pb.Basket, err error) {
	if err != nil {
		writeRPCError(w, err)
		return
	}
	if cart.Items == nil {
		cart.Items = []*pb.CartItem{}
	}
	writeJSON(w, 200, map[string]any{"items": cart.Items})
}

func (g *Gateway) getCart(w http.ResponseWriter, r *http.Request) {
	cart, err := g.Cart.Get(r.Context(), &pb.User{Owner: order.Owner(r.Context())})
	writeCart(w, cart, err)
}

func (g *Gateway) add(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ProductID int64 `json:"product_id"`
		Quantity  int64 `json:"quantity"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	if input.ProductID <= 0 {
		writeError(w, 400, "invalid product id", "INVALID_ID")
		return
	}
	cart, err := g.Cart.Add(r.Context(), &pb.CartItem{Owner: order.Owner(r.Context()), ProductId: input.ProductID, Quantity: input.Quantity})
	writeCart(w, cart, err)
}

func (g *Gateway) remove(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, 400, "invalid product id", "INVALID_ID")
		return
	}
	cart, err := g.Cart.Remove(r.Context(), &pb.CartItem{Owner: order.Owner(r.Context()), ProductId: id})
	writeCart(w, cart, err)
}

func (g *Gateway) checkout(w http.ResponseWriter, r *http.Request) {
	value, err := g.Cart.Checkout(r.Context(), &pb.User{Owner: order.Owner(r.Context())})
	if err != nil {
		writeRPCError(w, err)
		return
	}
	writeJSON(w, 201, shop.FromProto(value))
}

func writeRPCError(w http.ResponseWriter, err error) {
	s := status.Convert(err)
	switch s.Code() {
	case codes.Unavailable:
		writeError(w, 503, "service unavailable", "SERVICE_UNAVAILABLE")
	case codes.DeadlineExceeded:
		writeError(w, 504, "request timeout", "REQUEST_TIMEOUT")
	case codes.NotFound:
		switch s.Message() {
		case "product not found":
			writeError(w, 404, "product not found", "PRODUCT_NOT_FOUND")
		case "cart item not found":
			writeError(w, 404, "cart item not found", "CART_ITEM_NOT_FOUND")
		default:
			writeError(w, 404, "order not found", "ORDER_NOT_FOUND")
		}
	case codes.InvalidArgument:
		switch s.Message() {
		case "invalid quantity":
			writeError(w, 400, "invalid quantity", "INVALID_QUANTITY")
		case "invalid status":
			writeError(w, 400, "invalid status", "INVALID_STATUS")
		default:
			writeError(w, 400, "invalid order", "INVALID_ORDER")
		}
	case codes.FailedPrecondition:
		if s.Message() == "empty cart" {
			writeError(w, 409, "empty cart", "EMPTY_CART")
			return
		}
		writeError(w, 409, "status transition is not allowed", "INVALID_STATUS_TRANSITION")
	default:
		slog.Error("service failed", "error", err)
		writeError(w, 500, "internal server error", "INTERNAL_ERROR")
	}
}
