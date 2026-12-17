package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"ecommerce/internal/db"
	"ecommerce/internal/models"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

var ErrNotFound = errors.New("not found")

type Store struct {
	db *db.Store
}

func New(d *db.Store) *Store { return &Store{db: d} }

func ObjectID(s string) (bson.ObjectID, error) {
	return bson.ObjectIDFromHex(s)
}

func (s *Store) ensure(objID *bson.ObjectID) bson.ObjectID {
	if objID == nil || *objID == bson.NilObjectID {
		return bson.NewObjectID()
	}
	return *objID
}

// ---------- Users ----------

func (s *Store) CreateUser(ctx context.Context, u *models.User) error {
	if u.ID == bson.NilObjectID {
		u.ID = bson.NewObjectID()
	}
	u.CreatedAt = time.Now()
	_, err := s.db.Collection("users").InsertOne(ctx, u)
	return err
}

func (s *Store) UserByEmail(ctx context.Context, email string) (*models.User, error) {
	var u models.User
	err := s.db.Collection("users").FindOne(ctx, bson.M{"email": email}).Decode(&u)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	return &u, err
}

func (s *Store) UserByID(ctx context.Context, id bson.ObjectID) (*models.User, error) {
	var u models.User
	err := s.db.Collection("users").FindOne(ctx, bson.M{"_id": id}).Decode(&u)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	return &u, err
}

func (s *Store) UpdateUser(ctx context.Context, u *models.User) error {
	_, err := s.db.Collection("users").ReplaceOne(ctx, bson.M{"_id": u.ID}, u)
	return err
}

func (s *Store) UserCount(ctx context.Context) (int64, error) {
	return s.db.Collection("users").CountDocuments(ctx, bson.M{})
}

func (s *Store) Users(ctx context.Context, skip, limit int64) ([]models.User, error) {
	users, _, err := s.UsersSearch(ctx, "", skip, limit)
	return users, err
}

func (s *Store) UsersSearch(ctx context.Context, q string, skip, limit int64) ([]models.User, int64, error) {
	filter := bson.M{}
	if q != "" {
		rx := bson.M{"$regex": q, "$options": "i"}
		filter["$or"] = []bson.M{{"name": rx}, {"email": rx}}
	}
	total, err := s.db.Collection("users").CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	opts := options.Find().SetSkip(skip).SetLimit(limit).SetSort(bson.D{{Key: "created_at", Value: -1}})
	cur, err := s.db.Collection("users").Find(ctx, filter, opts)
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	var users []models.User
	return users, total, cur.All(ctx, &users)
}

// ---------- Categories ----------

func (s *Store) CreateCategory(ctx context.Context, c *models.Category) error {
	if c.ID == bson.NilObjectID {
		c.ID = bson.NewObjectID()
	}
	_, err := s.db.Collection("categories").InsertOne(ctx, c)
	return err
}

func (s *Store) UpdateCategory(ctx context.Context, c *models.Category) error {
	_, err := s.db.Collection("categories").ReplaceOne(ctx, bson.M{"_id": c.ID}, c)
	return err
}

func (s *Store) DeleteCategory(ctx context.Context, id bson.ObjectID) error {
	_, err := s.db.Collection("categories").DeleteOne(ctx, bson.M{"_id": id})
	return err
}

func (s *Store) CategoryByID(ctx context.Context, id bson.ObjectID) (*models.Category, error) {
	var c models.Category
	err := s.db.Collection("categories").FindOne(ctx, bson.M{"_id": id}).Decode(&c)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	return &c, err
}

func (s *Store) Categories(ctx context.Context) ([]models.Category, error) {
	cur, err := s.db.Collection("categories").Find(ctx, bson.M{}, options.Find().SetSort(bson.D{{Key: "name", Value: 1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var cats []models.Category
	return cats, cur.All(ctx, &cats)
}

// ---------- Products ----------

func (s *Store) CreateProduct(ctx context.Context, p *models.Product) error {
	if p.ID == bson.NilObjectID {
		p.ID = bson.NewObjectID()
	}
	p.CreatedAt = time.Now()
	_, err := s.db.Collection("products").InsertOne(ctx, p)
	return err
}

func (s *Store) UpdateProduct(ctx context.Context, p *models.Product) error {
	_, err := s.db.Collection("products").ReplaceOne(ctx, bson.M{"_id": p.ID}, p)
	return err
}

func (s *Store) DeleteProduct(ctx context.Context, id bson.ObjectID) error {
	_, err := s.db.Collection("products").DeleteOne(ctx, bson.M{"_id": id})
	return err
}

func (s *Store) ProductByID(ctx context.Context, id bson.ObjectID) (*models.Product, error) {
	var p models.Product
	err := s.db.Collection("products").FindOne(ctx, bson.M{"_id": id}).Decode(&p)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	return &p, err
}

func (s *Store) ProductBySlug(ctx context.Context, slug string) (*models.Product, error) {
	var p models.Product
	err := s.db.Collection("products").FindOne(ctx, bson.M{"slug": slug}).Decode(&p)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	return &p, err
}

type ProductFilter struct {
	CategoryID bson.ObjectID
	Search     string
	MinPrice   *int64
	MaxPrice   *int64
	Sort       string // "price_asc", "price_desc", "newest", "rating", ""
	Page       int
	PerPage    int
}

func (s *Store) Products(ctx context.Context, f ProductFilter) ([]models.Product, int64, error) {
	filter := bson.M{}
	if f.CategoryID != bson.NilObjectID {
		filter["category_id"] = f.CategoryID
	}
	if f.Search != "" {
		filter["$text"] = bson.M{"$search": f.Search}
	}
	priceFilter := bson.M{}
	if f.MinPrice != nil {
		priceFilter["$gte"] = *f.MinPrice
	}
	if f.MaxPrice != nil {
		priceFilter["$lte"] = *f.MaxPrice
	}
	if len(priceFilter) > 0 {
		filter["price_cents"] = priceFilter
	}

	page := f.Page
	if page < 1 {
		page = 1
	}
	perPage := f.PerPage
	if perPage < 1 {
		perPage = 12
	}

	count, err := s.db.Collection("products").CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}

	sort := bson.D{{Key: "created_at", Value: -1}}
	switch f.Sort {
	case "price_asc":
		sort = bson.D{{Key: "price_cents", Value: 1}}
	case "price_desc":
		sort = bson.D{{Key: "price_cents", Value: -1}}
	case "rating":
		sort = bson.D{{Key: "rating_avg", Value: -1}, {Key: "rating_count", Value: -1}}
	case "name":
		sort = bson.D{{Key: "name", Value: 1}}
	case "name_desc":
		sort = bson.D{{Key: "name", Value: -1}}
	case "stock_asc":
		sort = bson.D{{Key: "stock", Value: 1}}
	}

	opts := options.Find().
		SetSkip(int64((page - 1) * perPage)).
		SetLimit(int64(perPage)).
		SetSort(sort)
	cur, err := s.db.Collection("products").Find(ctx, filter, opts)
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	var products []models.Product
	return products, count, cur.All(ctx, &products)
}

// LowStockProducts returns products at or below the stock threshold, either
// at product level or on any variant.
func (s *Store) LowStockProducts(ctx context.Context, threshold int) ([]models.Product, error) {
	filter := bson.M{"$or": []bson.M{
		{"stock": bson.M{"$lte": threshold}},
		{"variants": bson.M{"$elemMatch": bson.M{"stock": bson.M{"$lte": threshold}}}},
	}}
	cur, err := s.db.Collection("products").Find(ctx, filter,
		options.Find().SetSort(bson.D{{Key: "stock", Value: 1}}).SetLimit(20))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var products []models.Product
	return products, cur.All(ctx, &products)
}

func (s *Store) FeaturedProducts(ctx context.Context, limit int64) ([]models.Product, error) {
	cur, err := s.db.Collection("products").Find(ctx,
		bson.M{"featured": true},
		options.Find().SetLimit(limit).SetSort(bson.D{{Key: "rating_avg", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var products []models.Product
	return products, cur.All(ctx, &products)
}

func (s *Store) ProductsByIDs(ctx context.Context, ids []bson.ObjectID) ([]models.Product, error) {
	cur, err := s.db.Collection("products").Find(ctx, bson.M{"_id": bson.M{"$in": ids}})
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var products []models.Product
	return products, cur.All(ctx, &products)
}

// ---------- Cart ----------

func (s *Store) CartByKey(ctx context.Context, key string) (*models.Cart, error) {
	var c models.Cart
	err := s.db.Collection("carts").FindOne(ctx, bson.M{"key": key}).Decode(&c)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	return &c, err
}

func (s *Store) SaveCart(ctx context.Context, c *models.Cart) error {
	c.UpdatedAt = time.Now()
	_, err := s.db.Collection("carts").ReplaceOne(ctx,
		bson.M{"key": c.Key}, c,
		options.Replace().SetUpsert(true))
	return err
}

func (s *Store) DeleteCart(ctx context.Context, key string) error {
	_, err := s.db.Collection("carts").DeleteOne(ctx, bson.M{"key": key})
	return err
}

// StaleCarts returns registered-user carts with items untouched since cutoff
// that haven't had a reminder sent yet.
func (s *Store) StaleCarts(ctx context.Context, cutoff time.Time) ([]models.Cart, error) {
	filter := bson.M{
		"user_id":          bson.M{"$ne": nil},
		"items.0":          bson.M{"$exists": true},
		"updated_at":       bson.M{"$lt": cutoff},
		"reminder_sent_at": bson.M{"$exists": false},
	}
	cur, err := s.db.Collection("carts").Find(ctx, filter,
		options.Find().SetSort(bson.D{{Key: "updated_at", Value: 1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var carts []models.Cart
	return carts, cur.All(ctx, &carts)
}

func (s *Store) MarkCartReminderSent(ctx context.Context, key string) error {
	now := time.Now()
	_, err := s.db.Collection("carts").UpdateOne(ctx,
		bson.M{"key": key},
		bson.M{"$set": bson.M{"reminder_sent_at": now}})
	return err
}

func (s *Store) MergeCart(ctx context.Context, fromKey, toKey string, userID *bson.ObjectID) error {
	from, err := s.CartByKey(ctx, fromKey)
	if err != nil {
		return err
	}
	to, err := s.CartByKey(ctx, toKey)
	if err != nil {
		to = &models.Cart{Key: toKey, UserID: userID, Items: []models.CartItem{}}
	}
	to.UserID = userID
	merged := map[string]int{}
	mergedVariant := map[string]string{}
	for _, it := range to.Items {
		k := it.ProductID.Hex() + ":" + it.VariantID
		merged[k] += it.Qty
		mergedVariant[k] = it.VariantID
	}
	for _, it := range from.Items {
		k := it.ProductID.Hex() + ":" + it.VariantID
		merged[k] += it.Qty
		mergedVariant[k] = it.VariantID
	}
	to.Items = to.Items[:0]
	for k, qty := range merged {
		parts := strings.SplitN(k, ":", 2)
		id, _ := bson.ObjectIDFromHex(parts[0])
		to.Items = append(to.Items, models.CartItem{ProductID: id, VariantID: mergedVariant[k], Qty: qty})
	}
	if from.CouponCode != "" {
		to.CouponCode = from.CouponCode
	}
	return s.SaveCart(ctx, to)
}

// ---------- Orders ----------

func (s *Store) CreateOrder(ctx context.Context, o *models.Order) error {
	if o.ID == bson.NilObjectID {
		o.ID = bson.NewObjectID()
	}
	o.CreatedAt = time.Now()
	_, err := s.db.Collection("orders").InsertOne(ctx, o)
	return err
}

func (s *Store) OrderByID(ctx context.Context, id bson.ObjectID) (*models.Order, error) {
	var o models.Order
	err := s.db.Collection("orders").FindOne(ctx, bson.M{"_id": id}).Decode(&o)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	return &o, err
}

func (s *Store) OrderByPaymentIntent(ctx context.Context, piID string) (*models.Order, error) {
	var o models.Order
	err := s.db.Collection("orders").FindOne(ctx, bson.M{"payment_intent_id": piID}).Decode(&o)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	return &o, err
}

func (s *Store) OrderByNumber(ctx context.Context, num string) (*models.Order, error) {
	var o models.Order
	err := s.db.Collection("orders").FindOne(ctx, bson.M{"order_number": num}).Decode(&o)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	return &o, err
}

func (s *Store) OrdersByUser(ctx context.Context, userID bson.ObjectID) ([]models.Order, error) {
	cur, err := s.db.Collection("orders").Find(ctx,
		bson.M{"user_id": userID},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var orders []models.Order
	return orders, cur.All(ctx, &orders)
}

func (s *Store) Orders(ctx context.Context, skip, limit int64) ([]models.Order, int64, error) {
	filter := bson.M{}
	count, _ := s.db.Collection("orders").CountDocuments(ctx, filter)
	cur, err := s.db.Collection("orders").Find(ctx, filter,
		options.Find().SetSkip(skip).SetLimit(limit).SetSort(bson.D{{Key: "created_at", Value: -1}}))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	var orders []models.Order
	return orders, count, cur.All(ctx, &orders)
}

func (s *Store) AllOrders(ctx context.Context) ([]models.Order, error) {
	cur, err := s.db.Collection("orders").Find(ctx, bson.M{},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var orders []models.Order
	return orders, cur.All(ctx, &orders)
}

func (s *Store) UpdateOrder(ctx context.Context, o *models.Order) error {
	res, err := s.db.Collection("orders").ReplaceOne(ctx, bson.M{"_id": o.ID}, o)
	if err == nil && res.MatchedCount == 0 {
		return errors.New("order not found for update")
	}
	return err
}

// Revenue returns total revenue from paid orders in cents.
func (s *Store) Revenue(ctx context.Context) (int64, error) {
	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"paid": true}}},
		{{Key: "$group", Value: bson.M{"_id": nil, "total": bson.M{"$sum": "$total_cents"}}}},
	}
	cur, err := s.db.Collection("orders").Aggregate(ctx, pipeline)
	if err != nil {
		return 0, err
	}
	var result []struct {
		Total int64 `bson:"total"`
	}
	if err := cur.All(ctx, &result); err != nil || len(result) == 0 {
		return 0, nil
	}
	return result[0].Total, nil
}

func (s *Store) UpdateOrderStatus(ctx context.Context, id bson.ObjectID, status string) error {
	_, err := s.db.Collection("orders").UpdateOne(ctx,
		bson.M{"_id": id},
		bson.M{"$set": bson.M{"status": status, "paid": status == models.OrderPaid || status == models.OrderShipped || status == models.OrderDelivered}})
	return err
}

func (s *Store) DecrementStock(ctx context.Context, productID bson.ObjectID, qty int) error {
	res, err := s.db.Collection("products").UpdateOne(ctx,
		bson.M{"_id": productID, "stock": bson.M{"$gte": qty}},
		bson.M{"$inc": bson.M{"stock": -qty}})
	if err == nil && res.MatchedCount == 0 {
		return errors.New("insufficient stock")
	}
	return err
}

func (s *Store) RestoreStock(ctx context.Context, productID bson.ObjectID, qty int) error {
	_, err := s.db.Collection("products").UpdateOne(ctx,
		bson.M{"_id": productID},
		bson.M{"$inc": bson.M{"stock": qty}})
	return err
}

// DecrementVariantStock decrements stock on a specific product variant.
func (s *Store) DecrementVariantStock(ctx context.Context, productID bson.ObjectID, variantID string, qty int) error {
	res, err := s.db.Collection("products").UpdateOne(ctx,
		bson.M{"_id": productID, "variants": bson.M{"$elemMatch": bson.M{"id": variantID, "stock": bson.M{"$gte": qty}}}},
		bson.M{"$inc": bson.M{"variants.$[v].stock": -qty}},
		options.UpdateOne().SetArrayFilters([]any{bson.M{"v.id": variantID}}))
	if err == nil && res.MatchedCount == 0 {
		return errors.New("insufficient variant stock")
	}
	return err
}

func (s *Store) RestoreVariantStock(ctx context.Context, productID bson.ObjectID, variantID string, qty int) error {
	_, err := s.db.Collection("products").UpdateOne(ctx,
		bson.M{"_id": productID, "variants.id": variantID},
		bson.M{"$inc": bson.M{"variants.$[v].stock": qty}},
		options.UpdateOne().SetArrayFilters([]any{bson.M{"v.id": variantID}}))
	return err
}

// ---------- Reviews ----------

func (s *Store) CreateReview(ctx context.Context, r *models.Review) error {
	if r.ID == bson.NilObjectID {
		r.ID = bson.NewObjectID()
	}
	r.CreatedAt = time.Now()
	_, err := s.db.Collection("reviews").InsertOne(ctx, r)
	if err == nil {
		s.recalcRating(ctx, r.ProductID)
	}
	return err
}

func (s *Store) ReviewsByProduct(ctx context.Context, productID bson.ObjectID) ([]models.Review, error) {
	cur, err := s.db.Collection("reviews").Find(ctx,
		bson.M{"product_id": productID},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var reviews []models.Review
	return reviews, cur.All(ctx, &reviews)
}

func (s *Store) ReviewExists(ctx context.Context, productID, userID bson.ObjectID) (bool, error) {
	n, err := s.db.Collection("reviews").CountDocuments(ctx, bson.M{"product_id": productID, "user_id": userID})
	return n > 0, err
}

func (s *Store) recalcRating(ctx context.Context, productID bson.ObjectID) {
	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"product_id": productID}}},
		{{Key: "$group", Value: bson.M{"_id": nil, "avg": bson.M{"$avg": "$rating"}, "count": bson.M{"$sum": 1}}}},
	}
	cur, err := s.db.Collection("reviews").Aggregate(ctx, pipeline)
	if err != nil {
		return
	}
	var result []struct {
		Avg   float64 `bson:"avg"`
		Count int     `bson:"count"`
	}
	if err := cur.All(ctx, &result); err != nil || len(result) == 0 {
		return
	}
	s.db.Collection("products").UpdateOne(ctx,
		bson.M{"_id": productID},
		bson.M{"$set": bson.M{"rating_avg": result[0].Avg, "rating_count": result[0].Count}})
}

// DeleteReviewByID removes a review if it belongs to the user (or user is admin),
// returns the product slug for redirect.
func (s *Store) AllReviews(ctx context.Context, limit int64) ([]models.Review, error) {
	cur, err := s.db.Collection("reviews").Find(ctx, bson.M{},
		options.Find().SetLimit(limit).SetSort(bson.D{{Key: "created_at", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var reviews []models.Review
	return reviews, cur.All(ctx, &reviews)
}

func (s *Store) DeleteReviewByIDAdmin(ctx context.Context, id bson.ObjectID) error {
	var r models.Review
	if err := s.db.Collection("reviews").FindOne(ctx, bson.M{"_id": id}).Decode(&r); err != nil {
		return err
	}
	if _, err := s.db.Collection("reviews").DeleteOne(ctx, bson.M{"_id": id}); err != nil {
		return err
	}
	s.recalcRating(ctx, r.ProductID)
	return nil
}

func (s *Store) DeleteReviewByID(ctx context.Context, id bson.ObjectID, u *models.User) (string, error) {
	var r models.Review
	err := s.db.Collection("reviews").FindOne(ctx, bson.M{"_id": id}).Decode(&r)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if r.UserID != u.ID && u.Role != models.RoleAdmin {
		return "", ErrNotFound
	}
	if _, err := s.db.Collection("reviews").DeleteOne(ctx, bson.M{"_id": id}); err != nil {
		return "", err
	}
	s.recalcRating(ctx, r.ProductID)
	var p models.Product
	if err := s.db.Collection("products").FindOne(ctx, bson.M{"_id": r.ProductID}).Decode(&p); err != nil {
		return "", nil
	}
	return p.Slug, nil
}

func (s *Store) DeleteReview(ctx context.Context, productID bson.ObjectID, userID bson.ObjectID) error {
	_, err := s.db.Collection("reviews").DeleteOne(ctx, bson.M{"product_id": productID, "user_id": userID})
	if err == nil {
		s.recalcRating(ctx, productID)
	}
	return err
}

// ---------- Questions ----------

func (s *Store) CreateQuestion(ctx context.Context, q *models.Question) error {
	if q.ID == bson.NilObjectID {
		q.ID = bson.NewObjectID()
	}
	q.CreatedAt = time.Now()
	_, err := s.db.Collection("questions").InsertOne(ctx, q)
	return err
}

func (s *Store) QuestionsByProduct(ctx context.Context, productID bson.ObjectID) ([]models.Question, error) {
	cur, err := s.db.Collection("questions").Find(ctx,
		bson.M{"product_id": productID},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var questions []models.Question
	return questions, cur.All(ctx, &questions)
}

func (s *Store) PendingQuestions(ctx context.Context) ([]models.Question, error) {
	cur, err := s.db.Collection("questions").Find(ctx,
		bson.M{"answered": false},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: 1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var questions []models.Question
	return questions, cur.All(ctx, &questions)
}

func (s *Store) AnswerQuestion(ctx context.Context, id bson.ObjectID, answer string) error {
	now := time.Now()
	res, err := s.db.Collection("questions").UpdateOne(ctx,
		bson.M{"_id": id},
		bson.M{"$set": bson.M{"answer": answer, "answered": true, "answered_at": now}})
	if err == nil && res.MatchedCount == 0 {
		return ErrNotFound
	}
	return err
}

func (s *Store) DeleteQuestion(ctx context.Context, id bson.ObjectID) error {
	_, err := s.db.Collection("questions").DeleteOne(ctx, bson.M{"_id": id})
	return err
}

// ---------- Saved addresses ----------

func (s *Store) AddressesByUser(ctx context.Context, userID bson.ObjectID) ([]models.SavedAddress, error) {
	cur, err := s.db.Collection("addresses").Find(ctx,
		bson.M{"user_id": userID},
		options.Find().SetSort(bson.D{{Key: "is_default", Value: -1}, {Key: "created_at", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var addrs []models.SavedAddress
	return addrs, cur.All(ctx, &addrs)
}

func (s *Store) CreateAddress(ctx context.Context, a *models.SavedAddress) error {
	if a.ID == bson.NilObjectID {
		a.ID = bson.NewObjectID()
	}
	a.CreatedAt = time.Now()
	if a.IsDefault {
		s.clearDefaultAddress(ctx, a.UserID)
	}
	_, err := s.db.Collection("addresses").InsertOne(ctx, a)
	return err
}

func (s *Store) DeleteAddress(ctx context.Context, id, userID bson.ObjectID) error {
	res, err := s.db.Collection("addresses").DeleteOne(ctx, bson.M{"_id": id, "user_id": userID})
	if err == nil && res.DeletedCount == 0 {
		return ErrNotFound
	}
	return err
}

func (s *Store) SetDefaultAddress(ctx context.Context, id, userID bson.ObjectID) error {
	var a models.SavedAddress
	if err := s.db.Collection("addresses").FindOne(ctx, bson.M{"_id": id, "user_id": userID}).Decode(&a); err != nil {
		return ErrNotFound
	}
	s.clearDefaultAddress(ctx, userID)
	_, err := s.db.Collection("addresses").UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": bson.M{"is_default": true}})
	return err
}

func (s *Store) AddressByID(ctx context.Context, id, userID bson.ObjectID) (*models.SavedAddress, error) {
	var a models.SavedAddress
	err := s.db.Collection("addresses").FindOne(ctx, bson.M{"_id": id, "user_id": userID}).Decode(&a)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	return &a, err
}

func (s *Store) clearDefaultAddress(ctx context.Context, userID bson.ObjectID) {
	s.db.Collection("addresses").UpdateMany(ctx,
		bson.M{"user_id": userID, "is_default": true},
		bson.M{"$set": bson.M{"is_default": false}})
}

// ---------- Coupons ----------

func (s *Store) CreateCoupon(ctx context.Context, c *models.Coupon) error {
	if c.ID == bson.NilObjectID {
		c.ID = bson.NewObjectID()
	}
	_, err := s.db.Collection("coupons").InsertOne(ctx, c)
	return err
}

func (s *Store) UpdateCoupon(ctx context.Context, c *models.Coupon) error {
	_, err := s.db.Collection("coupons").ReplaceOne(ctx, bson.M{"_id": c.ID}, c)
	return err
}

func (s *Store) DeleteCoupon(ctx context.Context, id bson.ObjectID) error {
	_, err := s.db.Collection("coupons").DeleteOne(ctx, bson.M{"_id": id})
	return err
}

func (s *Store) Coupons(ctx context.Context) ([]models.Coupon, error) {
	cur, err := s.db.Collection("coupons").Find(ctx, bson.M{}, options.Find().SetSort(bson.D{{Key: "code", Value: 1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var coupons []models.Coupon
	return coupons, cur.All(ctx, &coupons)
}

func (s *Store) CouponByID(ctx context.Context, id bson.ObjectID) (*models.Coupon, error) {
	var c models.Coupon
	err := s.db.Collection("coupons").FindOne(ctx, bson.M{"_id": id}).Decode(&c)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	return &c, err
}

func (s *Store) CouponByCode(ctx context.Context, code string) (*models.Coupon, error) {
	var c models.Coupon
	err := s.db.Collection("coupons").FindOne(ctx,
		bson.M{"code": bson.M{"$regex": "^" + code + "$", "$options": "i"}}).Decode(&c)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	return &c, err
}

// ---------- Wishlist ----------

func (s *Store) WishlistByUser(ctx context.Context, userID bson.ObjectID) (*models.Wishlist, error) {
	var w models.Wishlist
	err := s.db.Collection("wishlists").FindOne(ctx, bson.M{"user_id": userID}).Decode(&w)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	return &w, err
}

func (s *Store) SaveWishlist(ctx context.Context, w *models.Wishlist) error {
	_, err := s.db.Collection("wishlists").ReplaceOne(ctx,
		bson.M{"user_id": w.UserID}, w,
		options.Replace().SetUpsert(true))
	return err
}
